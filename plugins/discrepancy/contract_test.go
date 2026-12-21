package discrepancy

import (
	"context"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestReasonCodesTable(t *testing.T) {
	cases := []struct {
		code   ReasonCode
		status Status
		fault  string
		retry  Retry
		http   int
	}{
		{ReasonInvalidRequest, StatusFailed, "input", RetryFixRequest, http.StatusBadRequest},
		{ReasonIdempotencyKeyReused, StatusFailed, "input", RetryFixRequest, http.StatusBadRequest},
		{ReasonPermissionDenied, StatusFailed, "policy", RetryNone, http.StatusForbidden},
		{ReasonInsufficientEvidence, StatusFailed, "data", RetryLater, http.StatusConflict},
		{ReasonHumanReviewRequired, StatusFailed, "data", RetryLater, http.StatusConflict},
		{ReasonNoDiscrepancy, StatusFailed, "data", RetryNone, http.StatusConflict},
		{ReasonDuplicateOpenTicket, StatusFailed, "data", RetryNone, http.StatusConflict},
		{ReasonStoreUnavailable, StatusFailed, "infra:postgres", RetrySameKey, http.StatusServiceUnavailable},
		{ReasonCommitUnknown, StatusUnknown, "infra:postgres", RetrySameKey, http.StatusServiceUnavailable},
		{ReasonReadbackUnavailable, StatusUnknown, "infra:postgres", RetrySameKey, http.StatusServiceUnavailable},
		{ReasonVerifyMismatch, StatusUnknown, "code", RetryNone, http.StatusInternalServerError},
		{ReasonInternalError, StatusFailed, "code", RetryNone, http.StatusInternalServerError},
	}
	for _, c := range cases {
		r := resultFor(c.code)
		if r.Status != c.status || r.ReasonCode != c.code || r.Fault != c.fault || r.Retry != c.retry {
			t.Errorf("%s: được status=%s fault=%q retry=%s, muốn status=%s fault=%q retry=%s", c.code, r.Status, r.Fault, r.Retry, c.status, c.fault, c.retry)
		}
		if got := r.HTTPStatus(); got != c.http {
			t.Errorf("%s: mã HTTP %d, muốn %d", c.code, got, c.http)
		}
		if r.Detail == "" {
			t.Errorf("%s: thiếu detail (câu cố định theo mã lý do)", c.code)
		}
	}

	if u := internalResult(StatusUnknown); u.Status != StatusUnknown || u.ReasonCode != ReasonInternalError || u.Fault != "code" || u.Detail == "" {
		t.Errorf("INTERNAL_ERROR sau BEGIN: %+v", u)
	}
	if internalResult(StatusFailed).Detail == internalResult(StatusUnknown).Detail {
		t.Errorf("FAILED nói chắc chắn chưa ghi, UNKNOWN nói chưa biết: hai câu không được trùng")
	}
}

func TestDoneAndFaultClass(t *testing.T) {
	if got := (Result{Status: StatusDone}).HTTPStatus(); got != http.StatusOK {
		t.Errorf("DONE phải 200, được %d", got)
	}
	for fault, class := range map[string]string{"infra:postgres": "infra", "input": "input", "policy": "policy", "data": "data", "code": "code", "": ""} {
		if got := (Result{Fault: fault}).FaultClass(); got != class {
			t.Errorf("FaultClass(%q) = %q, muốn %q", fault, got, class)
		}
	}
}

func TestDetail_DoesNotLeakInternalErrors(t *testing.T) {
	banned := []string{"postgres", "pgx", "sql", "infra", "driver", "panic", "/home", ".go", "tenant_id"}
	for code := range reasons {
		for _, r := range []Result{resultFor(code), internalResult(StatusUnknown)} {
			low := strings.ToLower(r.Detail)
			for _, b := range banned {
				if strings.Contains(low, b) {
					t.Errorf("%s: detail %q lộ %q", code, r.Detail, b)
				}
			}
		}
	}
}

func TestRequest_AllowsOnlyFourFields(t *testing.T) {
	rt := reflect.TypeOf(Request{})
	var tags []string
	for i := range rt.NumField() {
		tags = append(tags, strings.Split(rt.Field(i).Tag.Get("json"), ",")[0])
	}
	slices.Sort(tags)
	if want := []string{"command_id", "day", "metric", "subject_key"}; !slices.Equal(tags, want) {
		t.Fatalf("trường của Request = %v, muốn đúng %v", tags, want)
	}
}

type auditCtxStore struct {
	Store
	mu          sync.Mutex
	calls       int
	errAtWrite  error
	deadline    time.Time
	hasDeadline bool
}

func (s *auditCtxStore) WriteAudit(ctx context.Context, a Audit) error {
	s.mu.Lock()
	s.calls++
	s.errAtWrite = ctx.Err()
	s.deadline, s.hasDeadline = ctx.Deadline()
	s.mu.Unlock()
	return s.Store.WriteAudit(ctx, a)
}

func TestAuditWrite_IgnoresCallerCancelWithOwnTimeout(t *testing.T) {
	var spy *auditCtxStore
	w := newWorld(t, func(d *Deps) { spy = &auditCtxStore{Store: d.Store}; d.Store = spy })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	o := w.pipe.Run(ctx, user("p-huy", "driver", "EX-03"), req(43, "EX-03", day1))
	if o.Result.ReasonCode != ReasonPermissionDenied {
		t.Fatalf("muốn PERMISSION_DENIED, được %+v", o.Result)
	}
	spy.mu.Lock()
	defer spy.mu.Unlock()
	if spy.calls != 1 {
		t.Fatalf("muốn đúng 1 lần ghi audit, được %d", spy.calls)
	}
	if spy.errAtWrite != nil {
		t.Errorf("ngữ cảnh ghi audit đã huỷ theo bên gọi: %v", spy.errAtWrite)
	}
	if !spy.hasDeadline {
		t.Fatalf("ngữ cảnh ghi audit không có hạn chót: kho không trả lời sẽ treo handler vô hạn")
	}
	if left := spy.deadline.Sub(start); left <= 0 || left > auditTimeout+time.Second {
		t.Errorf("hạn của lần ghi audit cách lúc chạy %v, muốn trong (0, %v]", left, auditTimeout)
	}
}

func TestBoundaryImport(t *testing.T) {
	for _, c := range []struct {
		dir    string
		forbid []string
	}{
		{".", []string{"/intelligence/"}},
		{"../../core/policy", []string{"/intelligence/", "/data/"}},
	} {
		deps := moduleDeps(t, c.dir)
		if !slices.Contains(deps, modulePath+"core/contracts") {
			t.Fatalf("%s: không thấy core/contracts trong phụ thuộc %v", c.dir, deps)
		}
		for _, d := range deps {
			for _, f := range c.forbid {
				if strings.Contains(d, f) {
					t.Errorf("%s phụ thuộc %s (cấm %s)", c.dir, d, f)
				}
			}
		}
	}
}

const modulePath = "github.com/luannt2002/eais/"

func moduleDeps(t *testing.T, dir string) []string {
	t.Helper()
	seen := map[string]bool{}
	var walk func(d string)
	walk = func(d string) {
		files, err := filepath.Glob(filepath.Join(d, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			tree, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, im := range tree.Imports {
				p, _ := strconv.Unquote(im.Path.Value)
				if !strings.HasPrefix(p, modulePath) || seen[p] {
					continue
				}
				seen[p] = true
				walk(filepath.Join("../..", strings.TrimPrefix(p, modulePath)))
			}
		}
	}
	walk(dir)
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}
