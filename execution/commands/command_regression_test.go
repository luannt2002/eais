package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/pipeline"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/intelligence/rag"
	"math/rand"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestA25QueryCommandVaoQuantityHoiNoNoiAlreadyCreateTicket(t *testing.T) {
	wd := loadDevWorld(t)
	td := wd.tenants["abc-infra"]
	ask := &pipeline.Ask{RT: wd.rt, Deps: pipeline.Deps{
		Directory: td.dir, Facts: td.facts, Knowledge: rag.NewMemoryIndex("abc-infra", nil), Model: &models.Extractive{},
		DataVersion: "a25", Now: func() time.Time { return wd.now },
	}}
	store := newMemStore()
	questions := []string{
		"Tạo phiếu kiểm tra chênh lệch máy EX-03 hôm qua",
		"Tạo phiếu kiểm tra chênh lệch dầu máy EX-03 hôm qua",
		"Tạo phiếu kiểm tra chênh lệch máy EX-03 hôm nay",
		"Tạo phiếu kiểm tra máy EX-03",
	}
	callers := []chayCaller{
		{ID: "u1", Role: "director", Tenant: "abc-infra"}, {ID: "u2", Role: "accountant", Tenant: "abc-infra"},
		{ID: "u3", Role: "project_manager", Scope: "PRJ-A", Tenant: "abc-infra"}, {ID: "u4", Role: "site_engineer", Scope: "PRJ-A", Tenant: "abc-infra"},
		{ID: "u5", Role: "driver", Scope: "EX-03", Tenant: "abc-infra"},
	}
	banned := []string{"đã tạo", "đã mở", "đã lập", "phiếu số", "mã phiếu", "đã ghi nhận phiếu"}
	for _, c := range callers {
		for _, q := range questions {
			out, err := ask.Handle(context.Background(), principalOf(c), contracts.AskRequest{ConversationID: "a25", MessageID: "a25", Text: q})
			if err != nil {
				t.Fatalf("%s hỏi %q: %v", c.Role, q, err)
			}
			text := strings.ToLower(out.Response.Answer)
			for _, b := range banned {
				if strings.Contains(text, b) {
					t.Errorf("(1) %s hỏi %q: câu trả lời khẳng định một phiếu đã tạo (%q): %q", c.Role, q, b, out.Response.Answer)
				}
			}
		}
	}
	if n := store.countOpen("abc-infra"); n != 0 {
		t.Fatalf("(2) số phiếu sau các câu lệnh ở luồng hỏi: %d, muốn 0", n)
	}
}

func TestA29CTracePermissionDeniedNoSplitNoBalanceLoadAndOutOfScope(t *testing.T) {
	w := newWorld(t)
	pm := user("p-3", "project_manager", "PRJ-A")
	notFound := w.run(pm, req(1, "EX-99", day1))
	outOfScope := w.run(pm, req(2, "EX-09", day1))
	wantFail(t, notFound, StatusFailed, ReasonPermissionDenied)
	wantFail(t, outOfScope, StatusFailed, ReasonPermissionDenied)

	a, b := notFound.Result, outOfScope.Result
	a.TraceID, b.TraceID = "", ""
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("kết quả hai lượt phải y hệt (trừ trace_id): %+v với %+v", a, b)
	}
	if notFound.Entity != "" || outOfScope.Entity != "" {
		t.Fatalf("vết không được nêu khoá máy nào là tồn tại: %q, %q", notFound.Entity, outOfScope.Entity)
	}
	if len(notFound.Steps) != len(outOfScope.Steps) {
		t.Fatalf("số bước khác nhau: %d và %d", len(notFound.Steps), len(outOfScope.Steps))
	}
	for i := range notFound.Steps {
		x, y := notFound.Steps[i], outOfScope.Steps[i]
		x.Input, y.Input = nil, nil
		if !reflect.DeepEqual(x, y) {
			t.Errorf("bước %s khác nhau ngoài đầu vào: %+v với %+v", x.Code, x, y)
		}
		for _, s := range append(append([]string{x.Decision, x.Reason, x.Error}, x.Output...), y.Reason) {
			for _, real := range []string{"ngoài phạm vi", "không có trong danh mục", "không tồn tại"} {
				if strings.Contains(strings.ToLower(s), real) {
					t.Errorf("bước %s lộ lý do thật %q trong %q (chỉ audit được giữ lý do thật)", x.Code, real, s)
				}
			}
		}
	}
}

type twinStore struct {
	Store
	calls    int
	after    int
	action   func()
	failFrom int
	failErr  error
}

func (s *twinStore) arm(after int, action func()) { s.calls, s.after, s.action = 0, after, action }

func (s *twinStore) failAt(from int, err error) { s.calls, s.failFrom, s.failErr = 0, from, err }

func (s *twinStore) FindLedger(ctx context.Context, caller, commandID string) (LedgerRecord, bool, error) {
	s.calls++
	if s.failFrom > 0 && s.calls >= s.failFrom {
		return LedgerRecord{}, false, s.failErr
	}
	led, found, err := s.Store.FindLedger(ctx, caller, commandID)
	if s.after > 0 && s.calls == s.after && s.action != nil {
		s.action()
	}
	return led, found, err
}

func twinWorld(t *testing.T) (*world, *twinStore, *Pipeline) {
	t.Helper()
	var raw Store
	hook := &twinStore{}
	w := newWorld(t, func(d *Deps) { raw, hook.Store, d.Store = d.Store, d.Store, hook })
	d := w.deps
	d.Store = raw
	twin, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	return w, hook, twin
}

func TestR5ThayTicketOfVersionSinhChangeThenReplay(t *testing.T) {
	w, hook, twin := twinWorld(t)
	p, r := user("p-1", "director", ""), req(900, "EX-03", day1)
	var first Outcome
	hook.arm(1, func() { first = twin.Run(context.Background(), p, r) })

	second := w.run(p, r)
	tk := wantDone(t, first, false)
	again := wantDone(t, second, true)
	if again.ID != tk.ID {
		t.Fatalf("phát lại phải trả đúng phiếu của bản sinh đôi: %s và %s", again.ID, tk.ID)
	}
	assertSteps(t, second, "")
	if c4b := second.Steps[stLedger]; c4b.Status != StepOK || c4b.Decision != "phát lại" {
		t.Fatalf("C4b phải ok và ghi 'phát lại': %+v", c4b)
	}

	if c5 := second.Steps[stRules]; c5.Status != StepOK || !strings.Contains(c5.Reason, "Derive đã chạy") || !slices.Contains(c5.Output, "open_ticket="+tk.ID) {
		t.Fatalf("phát lại do R5: C5 phải ok, ghi Derive đã chạy và phiếu OPEN đã thấy; được %+v", c5)
	}
	if c6 := second.Steps[stWrite]; c6.Status != StepSkipped || c6.Reason != "phát lại (R5 thấy phiếu của chính khoá lệnh này): không ghi" {
		t.Fatalf("phát lại do R5: C6 skipped với lý do R5; được %+v", c6)
	}
	w.check(tenantA, want{tickets: 1, ledger: 1, executed: 1, replayed: 1})
	w.counters(1, 1)
}

func TestR5ThayTicketOpenWhenKeyJustIsValidForNoiValidDifferentThenIsKeyValidAgain(t *testing.T) {
	w, hook, twin := twinWorld(t)
	other := user("p-0", "accountant", "")
	wantDone(t, w.run(other, req(899, "EX-04", day1)), false)
	p := user("p-1", "director", "")
	rA, rB := req(900, "EX-03", day1), req(900, "EX-04", day1)
	hook.arm(1, func() { wantDone(t, twin.Run(context.Background(), p, rA), false) })

	b := w.run(p, rB)
	wantFail(t, b, StatusFailed, ReasonIdempotencyKeyReused)
	if b.Result.Fault != "input" || b.Result.Retry != RetryFixRequest || b.Result.Ticket != nil {
		t.Fatalf("IDEMPOTENCY_KEY_REUSED: fault input, retry fix_request, không phiếu: %+v", b.Result)
	}
	assertSteps(t, b, "C4b")
	w.check(tenantA, want{tickets: 2, ledger: 2, executed: 2, refused: 1})
	if n := len(w.store.audits(tenantA, AuditRefused, ReasonIdempotencyKeyReused, "p-1")); n != 1 {
		t.Fatalf("audit REFUSED IDEMPOTENCY_KEY_REUSED = %d, muốn 1", n)
	}
}

func TestR5NoReturnAgainAllowedNumberCommandThenStoreUnavailable(t *testing.T) {
	w, hook, _ := twinWorld(t)
	wantDone(t, w.run(user("p-0", "accountant", ""), req(901, "EX-03", day1)), false)
	boom := errors.New("lỗi thô: kho không trả lời lần tra thứ hai")
	hook.failAt(2, boom)

	o := w.run(user("p-1", "director", ""), req(902, "EX-03", day1))
	wantFail(t, o, StatusFailed, ReasonStoreUnavailable)
	if o.Result.Fault != "infra:postgres" || o.Result.Retry != RetrySameKey || !errors.Is(o.Cause, boom) {
		t.Fatalf("STORE_UNAVAILABLE: infra:postgres, same_key, lỗi gốc ở Cause: %+v, %v", o.Result, o.Cause)
	}
	assertSteps(t, o, "C4b")
	w.check(tenantA, want{tickets: 1, ledger: 1, executed: 1})
	w.counters(1, 0)
}

type jitterReads struct {
	Store
	n atomic.Int64
}

func (j *jitterReads) pause() {
	rng := rand.New(rand.NewSource(j.n.Add(1)))
	if rng.Intn(3) == 0 {
		runtime.Gosched()
	}
	time.Sleep(time.Duration(rng.Intn(300)) * time.Microsecond)
}

func (j *jitterReads) FindLedger(ctx context.Context, caller, commandID string) (LedgerRecord, bool, error) {
	j.pause()
	return j.Store.FindLedger(ctx, caller, commandID)
}

func (j *jitterReads) FindOpenTicket(ctx context.Context, subjectKey, metric, day string) (TicketRef, bool, error) {
	j.pause()
	return j.Store.FindOpenTicket(ctx, subjectKey, metric, day)
}

func TestSendAgainLineThoiNoRaoEachTurnAllDone(t *testing.T) {
	const lanes, rounds = 6, 100
	p, r := user("p-1", "director", ""), req(903, "EX-03", day1)
	for round := range rounds {
		w := newWorld(t, func(d *Deps) { d.Store = &jitterReads{Store: d.Store} })
		outs := make([]Outcome, lanes)
		var wg sync.WaitGroup
		for i := range lanes {
			wg.Add(1)
			go func() {
				defer wg.Done()
				outs[i] = w.pipe.Run(context.Background(), p, r)
			}()
		}
		wg.Wait()
		ids, fresh := map[string]bool{}, 0
		for _, o := range outs {
			if o.Result.Status != StatusDone {
				t.Fatalf("vòng %d: lượt gửi lại của chính một lệnh nhận %s/%s, muốn DONE (cùng khoá, cùng nội dung)", round, o.Result.Status, o.Result.ReasonCode)
			}
			ids[o.Result.Ticket.ID] = true
			if !o.Result.Replayed {
				fresh++
			}
		}
		if len(ids) != 1 || fresh != 1 || w.store.countOpen(tenantA) != 1 {
			t.Fatalf("vòng %d: muốn đúng 1 mã phiếu và 1 lượt replayed=false, được %d mã, %d lượt mới, %d phiếu ở kho", round, len(ids), fresh, w.store.countOpen(tenantA))
		}
	}
}

func TestTurnDoneAfterPhanKindAgainWithoutStepLech(t *testing.T) {
	w := newWorld(t)
	const n = 4
	var prs []contracts.Principal
	var reqs []Request
	for range n {
		prs, reqs = append(prs, user("p-1", "director", "")), append(reqs, req(904, "EX-03", day1))
	}
	reclassified := 0
	for _, o := range w.race(prs, reqs) {
		wantDone(t, o, o.Result.Replayed)
		assertSteps(t, o, "")
		if !o.Result.Replayed {
			continue
		}
		if c6 := o.Steps[stWrite]; c6.Status != StepOK || !strings.Contains(c6.Reason, "phát lại sau vi phạm khoá duy nhất") {
			t.Fatalf("C6 của lượt phát lại sau 23505 phải ok kèm lý do 'phát lại sau vi phạm khoá duy nhất': %+v", c6)
		}
		reclassified++
	}
	if reclassified != n-1 {
		t.Fatalf("muốn %d lượt phát lại sau phân loại lại, được %d", n-1, reclassified)
	}
}

func TestErrorArrayStartCommitUnknownLuonIsUnknown(t *testing.T) {
	cases := map[string]error{
		"trước COMMIT cộng từ COMMIT":     errors.Join(ErrBeforeCommit, ErrCommitUnknown),
		"từ COMMIT cộng trước COMMIT":     errors.Join(ErrCommitUnknown, ErrBeforeCommit),
		"vi phạm khoá cộng từ COMMIT":     errors.Join(ErrUniqueViolation, ErrCommitUnknown),
		"cả ba dấu":                       errors.Join(ErrBeforeCommit, ErrUniqueViolation, ErrCommitUnknown),
		"bọc nhiều tầng":                  fmt.Errorf("tầng ngoài: %w", errors.Join(ErrBeforeCommit, fmt.Errorf("tầng trong: %w", ErrCommitUnknown))),
		"hai %w trong một lời gọi Errorf": fmt.Errorf("%w; %w", ErrBeforeCommit, ErrCommitUnknown),
	}
	for name, werr := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, func(d *Deps) { d.Store = &failReads{Store: d.Store, write: werr} })
			o := w.run(user("p-1", "director", ""), req(910, "EX-03", day1))
			wantFail(t, o, StatusUnknown, ReasonCommitUnknown)
			if o.Result.Fault != "infra:postgres" || o.Result.Retry != RetrySameKey {
				t.Fatalf("COMMIT_UNKNOWN: infra:postgres, same_key: %+v", o.Result)
			}
			assertSteps(t, o, "C6")
			w.check(tenantA, want{})
		})
	}
}

type panicAt struct {
	Store
	method     string
	afterWrite bool
}

func (p panicAt) FindLedger(ctx context.Context, caller, commandID string) (LedgerRecord, bool, error) {
	if p.method == "FindLedger" {
		panic("panic của kho ở FindLedger")
	}
	return p.Store.FindLedger(ctx, caller, commandID)
}

func (p panicAt) WriteTicket(ctx context.Context, u WriteUnit) error {
	if p.method == "WriteTicket" {
		if p.afterWrite {
			_ = p.Store.WriteTicket(ctx, u)
		}
		panic("panic của kho ở WriteTicket")
	}
	return p.Store.WriteTicket(ctx, u)
}

func (p panicAt) ReadBack(ctx context.Context, caller, commandID, ticketID string) (Stored, error) {
	if p.method == "ReadBack" {
		panic("panic của kho ở ReadBack")
	}
	return p.Store.ReadBack(ctx, caller, commandID, ticketID)
}

func (p panicAt) WriteAudit(ctx context.Context, a Audit) error {
	if p.method == "WriteAudit" {
		panic("panic của kho ở WriteAudit")
	}
	return p.Store.WriteAudit(ctx, a)
}

type panicDir struct{ value any }

func (d panicDir) Entities(context.Context, ...string) ([]entityresolution.Entity, error) {
	panic(d.value)
}

type panicFacts struct{ sourceoftruth.Store }

func (panicFacts) Facts(context.Context, string, []string, time.Time, time.Time) ([]sourceoftruth.Fact, error) {
	panic("panic của kho số liệu")
}

func runBatPanic(w *world, pr contracts.Principal, rq Request) (o Outcome, leaked any) {
	defer func() { leaked = recover() }()
	return w.run(pr, rq), nil
}

func codeIndex(t *testing.T, o Outcome, code string) int {
	t.Helper()
	for i, s := range o.Steps {
		if s.Code == code {
			return i
		}
	}
	t.Fatalf("không có bước %s", code)
	return -1
}

func TestRunOnPanicAndPhanKindByDiemWrite(t *testing.T) {
	boomNow := func() time.Time { panic("panic của đồng hồ") }
	boomID := func() string { panic("panic của bộ sinh mã") }
	director, engineer := user("p-1", "director", ""), user("p-se", "site_engineer", "PRJ-A")
	cases := []struct {
		name    string
		arm     func(*Deps)
		pr      contracts.Principal
		status  Status
		errStep string
		tickets int
		refused bool
	}{
		{"đồng hồ của Deps panic lúc dựng lượt", func(d *Deps) { d.Now = boomNow }, director, StatusFailed, "C0", 0, false},
		{"bộ sinh mã của Deps panic lúc dựng lượt", func(d *Deps) { d.NewID = boomID }, director, StatusFailed, "C0", 0, false},
		{"danh mục thực thể panic ở C4", func(d *Deps) { d.Directory = panicDir{"panic của danh mục"} }, director, StatusFailed, "C4", 0, false},
		{"sổ lệnh panic ở C4b", func(d *Deps) { d.Store = panicAt{Store: d.Store, method: "FindLedger"} }, director, StatusFailed, "C4b", 0, false},
		{"kho số liệu panic ở C5", func(d *Deps) { d.Facts = panicFacts{d.Facts} }, director, StatusFailed, "C5", 0, false},
		{"mã phiếu: bộ sinh mã panic ở C6 trước khi gọi đơn vị ghi", func(d *Deps) {
			n := 0
			d.NewID = func() string {
				if n++; n > 1 {
					panic("panic của bộ sinh mã lúc lập phiếu")
				}
				return "trace-1"
			}
		}, director, StatusFailed, "C6", 0, false},
		{"ghi audit của lượt bị từ chối panic ở C7", func(d *Deps) { d.Store = panicAt{Store: d.Store, method: "WriteAudit"} }, engineer, StatusFailed, "C7", 0, true},
		{"đơn vị ghi phiếu panic trước commit", func(d *Deps) { d.Store = panicAt{Store: d.Store, method: "WriteTicket"} }, director, StatusUnknown, "C6", 0, false},
		{"đơn vị ghi phiếu panic sau commit", func(d *Deps) { d.Store = panicAt{Store: d.Store, method: "WriteTicket", afterWrite: true} }, director, StatusUnknown, "C6", 1, false},
		{"đọc lại panic sau khi ghi", func(d *Deps) { d.Store = panicAt{Store: d.Store, method: "ReadBack"} }, director, StatusUnknown, "C7", 1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, c.arm)
			o, leaked := runBatPanic(w, c.pr, req(950, "EX-03", day1))
			if leaked != nil {
				t.Fatalf("panic lọt ra khỏi Run (không có Result, không vết): %v", leaked)
			}
			wantFail(t, o, c.status, ReasonInternalError)
			if o.Result.Fault != "code" || o.Result.Retry != RetryNone || strings.Contains(strings.ToLower(o.Result.Detail), "panic") {
				t.Fatalf("INTERNAL_ERROR: fault code, retry none, detail không lộ panic: %+v", o.Result)
			}
			if len(o.Steps) != 9 {
				t.Fatalf("vết phải đủ chín bước, được %d", len(o.Steps))
			}
			errAt := o.Steps[codeIndex(t, o, c.errStep)]
			if errAt.Status != StepError || errAt.Fault != "code" || !strings.Contains(errAt.Error, "panic") {
				t.Fatalf("bước %s phải là error, fault code, giữ thông tin panic: %+v", c.errStep, errAt)
			}
			if c.refused {
				assertSteps(t, o, "C4")
			} else {
				assertSteps(t, o, c.errStep)
			}
			if c7 := o.Steps[stVerify]; c7.Status == StepSkipped {
				t.Fatalf("C7 không bao giờ skipped: %+v", c7)
			}
			if o.Cause == nil || !strings.Contains(o.Cause.Error(), "panic của") {
				t.Fatalf("Cause phải giữ thông tin panic: %v", o.Cause)
			}
			if got := len(w.store.ticketList(tenantA)); got != c.tickets {
				t.Fatalf("phiếu ở kho = %d, muốn %d", got, c.tickets)
			}
			w.check(tenantA, want{tickets: c.tickets, ledger: c.tickets, executed: c.tickets})
		})
	}
}

func TestAfterPanicReplaySendAgainSameKeyReplay(t *testing.T) {
	w := newWorld(t, func(d *Deps) { d.Store = panicAt{Store: d.Store, method: "ReadBack"} })
	p, r := user("p-1", "director", ""), req(951, "EX-03", day1)
	if _, leaked := runBatPanic(w, p, r); leaked != nil {
		t.Fatalf("panic lọt ra khỏi Run: %v", leaked)
	}
	stored := w.onlyTicket()
	w.deps.Store = w.probe
	w.restart()
	again := wantDone(t, w.run(p, r), true)
	if again.ID != stored.ID {
		t.Fatalf("gửi lại phải phát lại đúng phiếu đã commit: %s và %s", again.ID, stored.ID)
	}
}

func TestPanicWhenReplayReplayIsUnknown(t *testing.T) {
	w := newWorld(t)
	p, r := user("p-1", "director", ""), req(952, "EX-03", day1)
	wantDone(t, w.run(p, r), false)
	w.deps.Store = panicAt{Store: w.probe, method: "ReadBack"}
	w.restart()
	o, leaked := runBatPanic(w, p, r)
	if leaked != nil {
		t.Fatalf("panic lọt ra khỏi Run: %v", leaked)
	}
	wantFail(t, o, StatusUnknown, ReasonInternalError)
	if c4b := o.Steps[stLedger]; c4b.Status != StepOK || c4b.Decision != "phát lại" {
		t.Fatalf("C4b vẫn ghi 'phát lại': %+v", c4b)
	}
	if c7 := o.Steps[stVerify]; c7.Status != StepError || c7.Fault != "code" {
		t.Fatalf("C7 phải là error: %+v", c7)
	}
	w.check(tenantA, want{tickets: 1, ledger: 1, executed: 1})
}

func TestPanicIsErrorThenCauseBocTableW(t *testing.T) {
	sentinel := errors.New("lỗi mốc của panic")
	w := newWorld(t, func(d *Deps) { d.Directory = panicDir{sentinel} })
	o, leaked := runBatPanic(w, user("p-1", "director", ""), req(953, "EX-03", day1))
	if leaked != nil {
		t.Fatalf("panic lọt ra khỏi Run: %v", leaked)
	}
	if !errors.Is(o.Cause, sentinel) {
		t.Fatalf("Cause phải bọc được giá trị panic là error: %v", o.Cause)
	}
	if e := o.Steps[stPermission].Error; strings.Contains(e, "\n") || !strings.Contains(e, sentinel.Error()) {
		t.Fatalf("Step.Error chỉ một dòng, nêu giá trị panic: %q", e)
	}
}

type dirCounter struct {
	entityresolution.Directory
	reads     atomic.Int64
	flipAfter int64
}

func (d *dirCounter) Entities(ctx context.Context, types ...string) ([]entityresolution.Entity, error) {
	n := d.reads.Add(1)
	if d.flipAfter > 0 && n > d.flipAfter {
		return nil, nil
	}
	return d.Directory.Entities(ctx, types...)
}

func countedWorld(t *testing.T) (*world, *dirCounter) {
	t.Helper()
	dc := &dirCounter{}
	w := newWorld(t, func(d *Deps) { dc.Directory, d.Directory = d.Directory, dc })
	return w, dc
}

func TestC4ReadDanhSectionValidSingleLaneForEachKindKey(t *testing.T) {
	w, dc := countedWorld(t)
	pm := user("p-pm", "project_manager", "PRJ-A")
	keys := map[string]string{
		"không tồn tại": "EX-99", "ngoài phạm vi": "EX-09", "ký tự SQL": "EX-03'; DROP TABLE eais_discrepancy_tickets; --",
		"dấu nháy": `EX-03"`, "khác hoa thường": "ex-03", "trong phạm vi": "EX-03",
	}
	i := 0
	for name, key := range keys {
		i++
		before := dc.reads.Load()
		w.run(pm, req(1100+i, key, day1))
		if n := dc.reads.Load() - before; n != 1 {
			t.Errorf("%s: C4 đọc danh mục %d lần, muốn đúng 1", name, n)
		}
	}
}

func TestC4ComputeScopeTrenSameAnhChupWithLaneReadDanhSection(t *testing.T) {
	w, dc := countedWorld(t)
	dc.flipAfter = 1
	pm := user("p-pm", "project_manager", "PRJ-A")
	wantDone(t, w.run(pm, req(1110, "EX-03", day1)), false)
}

func TestStepFaultArrayLabelThatOfThanhPhanHong(t *testing.T) {
	cases := []struct {
		name     string
		arm      func(*world)
		stop     string
		stepFlt  string
		resFault string
	}{
		{"danh mục có nhãn", func(w *world) {
			w.data.dirErr = contracts.Errorf(contracts.Infra("directory"), "danh mục hỏng")
		}, "C4", "infra:directory", "infra:postgres"},
		{"số liệu có nhãn", func(w *world) {
			w.data.factsErr = contracts.Errorf(contracts.Infra("facts"), "số liệu hỏng")
		}, "C5", "infra:facts", "infra:postgres"},
		{"sổ lệnh không nhãn", func(w *world) {
			w.deps.Store = &failReads{Store: w.probe, ledger: errors.New("lỗi thô")}
			w.restart()
		}, "C4b", "infra:postgres", "infra:postgres"},
		{"đơn vị ghi có nhãn", func(w *world) {
			w.deps.Store = &failReads{Store: w.probe, write: contracts.Label(contracts.Infra("pgx"), fmt.Errorf("%w: x", ErrBeforeCommit))}
			w.restart()
		}, "C6", "infra:pgx", "infra:postgres"},
		{"đọc lại có nhãn", func(w *world) {
			w.deps.Store = &readMutator{Store: w.probe, readErr: contracts.Errorf(contracts.Infra("replica"), "đọc lại hỏng")}
			w.restart()
		}, "C7", "infra:replica", "infra:postgres"},
		{"đọc lại không nhãn", func(w *world) {
			w.deps.Store = &readMutator{Store: w.probe, readErr: errors.New("lỗi thô")}
			w.restart()
		}, "C7", "infra:postgres", "infra:postgres"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			c.arm(w)
			o := w.run(user("p-1", "director", ""), req(1120, "EX-03", day1))
			if o.Result.Fault != c.resFault {
				t.Fatalf("Result.Fault = %q, muốn nhãn của bảng §2.4 %q", o.Result.Fault, c.resFault)
			}
			assertSteps(t, o, c.stop)
			if got := o.Steps[codeIndex(t, o, c.stop)].Fault; got != c.stepFlt {
				t.Fatalf("Step.Fault của %s = %q, muốn %q", c.stop, got, c.stepFlt)
			}
		})
	}
}

func TestResultJSONChiInLopLoi(t *testing.T) {
	for code := range reasons {
		r := resultFor(code)
		for how, v := range map[string]any{"giá trị": r, "con trỏ": &r} {
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
			if m["fault"] != r.FaultClass() || strings.Contains(string(b), "postgres") {
				t.Errorf("%s (%s): JSON phải mang fault=%q và không có tên thành phần: %s", code, how, r.FaultClass(), b)
			}
		}
		if r.Fault != reasons[code].fault {
			t.Errorf("%s: Fault trong tiến trình phải giữ nhãn đầy đủ %q, được %q", code, reasons[code].fault, r.Fault)
		}
	}
	if (Result{Status: StatusDone}).FaultClass() != "" {
		t.Errorf("DONE không có lớp lỗi")
	}
}

func TestResultJSONGiuHinhMuc25(t *testing.T) {
	w := newWorld(t)
	p := user("p-1", "director", "")
	decode := func(r Result) map[string]any {
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	keys := func(m map[string]any) []string {
		var out []string
		for k := range m {
			out = append(out, k)
		}
		return out
	}
	hasAll := func(m map[string]any, want ...string) bool {
		for _, k := range want {
			if _, ok := m[k]; !ok {
				return false
			}
		}
		return true
	}

	done := decode(w.run(p, req(1130, "EX-03", day1)).Result)
	if !hasAll(done, "status", "reason_code", "detail", "retry", "replayed", "ticket", "trace_id") || hasAll(done, "fault") || hasAll(done, "invalid_fields") {
		t.Fatalf("JSON của DONE sai hình: %v", keys(done))
	}
	if tk, _ := done["ticket"].(map[string]any); !hasAll(tk, "id", "status", "subject_key", "metric", "day", "left", "right", "diff", "approx") {
		t.Fatalf("ticket của DONE thiếu trường: %v", keys(tk))
	}
	dup := decode(w.run(p, req(1131, "EX-03", day1)).Result)
	if tk, _ := dup["ticket"].(map[string]any); len(tk) != 2 || !hasAll(tk, "id", "status") || dup["fault"] != "data" {
		t.Fatalf("JSON của DUPLICATE_OPEN_TICKET: ticket chỉ có id và status, fault=data: %v", dup)
	}
	bad := decode(w.run(p, Request{}).Result)
	if !hasAll(bad, "invalid_fields") || bad["fault"] != "input" || hasAll(bad, "ticket") {
		t.Fatalf("JSON của INVALID_REQUEST: %v", bad)
	}
}

func TestC0RejectChainUTF8Hong(t *testing.T) {
	const bad = "\xff\xfe"
	good := req(1140, "EX-03", day1)
	with := func(f func(*Request)) Request { r := good; f(&r); return r }
	cases := []struct {
		name   string
		req    Request
		fields []string
	}{
		{"subject_key", with(func(r *Request) { r.SubjectKey = "EX-03" + bad }), []string{"subject_key"}},
		{"metric", with(func(r *Request) { r.Metric = "issue_vs_measured" + bad }), []string{"metric"}},
		{"day", with(func(r *Request) { r.Day = day1 + bad }), []string{"day"}},
		{"command_id", with(func(r *Request) { r.CommandID = good.CommandID[:34] + bad }), []string{"command_id"}},
		{"byte thừa đầu chuỗi nhiều byte", with(func(r *Request) { r.SubjectKey = "\x80EX-03" }), []string{"subject_key"}},
		{"chuỗi nhiều byte bị cắt giữa chừng", with(func(r *Request) { r.SubjectKey = "EX-03\xe2\x82" }), []string{"subject_key"}},
		{"ba trường cùng hỏng", with(func(r *Request) { r.SubjectKey, r.Metric, r.Day = bad, bad, bad }), []string{"subject_key", "metric", "day"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			o := w.run(user("p-1", "director", ""), c.req)
			wantFail(t, o, StatusFailed, ReasonInvalidRequest)
			if fmt.Sprint(o.Result.InvalidFields) != fmt.Sprint(c.fields) {
				t.Fatalf("invalid_fields = %v, muốn %v", o.Result.InvalidFields, c.fields)
			}
			assertSteps(t, o, "C0")
			for _, s := range o.Steps {
				for _, str := range append(append([]string{s.Decision, s.Reason, s.Error}, s.Input...), s.Output...) {
					if !utf8.ValidString(str) || strings.ContainsRune(str, 0) {
						t.Fatalf("bước %s mang chuỗi UTF-8 hỏng hoặc NUL: %q", s.Code, str)
					}
				}
			}
			if !utf8.ValidString(o.Question) || strings.ContainsRune(o.Question, 0) {
				t.Fatalf("Question mang chuỗi UTF-8 hỏng hoặc NUL: %q", o.Question)
			}
			w.check(tenantA, want{})
			w.counters(0, 0)
		})
	}
	t.Run("UTF-8 hợp lệ nhiều byte không bị chặn ở C0", func(t *testing.T) {
		w := newWorld(t)
		o := w.run(user("p-1", "director", ""), with(func(r *Request) { r.SubjectKey = "Máy xúc 03 – ĐỎ" }))
		wantFail(t, o, StatusFailed, ReasonPermissionDenied)
		assertSteps(t, o, "C4")
	})
}

func TestC3RejectDateYearNo(t *testing.T) {
	for _, day := range []string{"0000-01-01", "0000-06-15", "0000-12-31"} {
		t.Run("từ chối "+day, func(t *testing.T) {
			w := newWorld(t)
			o := w.run(user("p-1", "director", ""), req(1150, "EX-03", day))
			wantFail(t, o, StatusFailed, ReasonInvalidRequest)
			if fmt.Sprint(o.Result.InvalidFields) != "[day]" {
				t.Fatalf("invalid_fields = %v, muốn [day]", o.Result.InvalidFields)
			}
			assertSteps(t, o, "C3")
			w.check(tenantA, want{})
		})
	}
	for _, day := range []string{"0001-01-01", "1000-05-05", "1900-01-01"} {
		t.Run("không chặn "+day, func(t *testing.T) {
			w := newWorld(t)
			o := w.run(user("p-1", "director", ""), req(1151, "EX-03", day))
			wantFail(t, o, StatusFailed, ReasonInsufficientEvidence)
			assertSteps(t, o, "C5")
		})
	}
}

func TestNewRejectsNegativeOrNonNumericMinAbsDiff(t *testing.T) {
	w := newWorld(t)
	for name, v := range map[string]string{"âm": "-1", "âm thập phân": "-0.5", "không phải số": "abc"} {
		d := w.deps
		d.Tool.MinAbsDiff = v
		if p, err := New(d); err == nil || p != nil || !strings.Contains(err.Error(), "MinAbsDiff") {
			t.Errorf("%s: New phải từ chối và nêu MinAbsDiff, được %v, %v", name, p, err)
		}
	}
	d := w.deps
	d.Tool.MinAbsDiff = "-1"
	if _, err := New(d); err == nil || !strings.Contains(err.Error(), "không được âm") {
		t.Errorf("lời của New cho ngưỡng âm phải là lời chung với LoadTools (không được âm): %v", err)
	}
	for _, v := range []string{"", "0", "0.5", "100"} {
		d := w.deps
		d.Tool.MinAbsDiff = v
		if _, err := New(d); err != nil {
			t.Errorf("ngưỡng %q phải được nhận: %v", v, err)
		}
	}
}

func TestLoadToolsRejectNameToolUninstalledInGoi(t *testing.T) {
	pol, cat := loadFakePack(t)
	const body = "    capability: tickets.create\n    metrics: [issue_vs_measured]\n"
	cases := []struct {
		name    string
		yaml    string
		wantErr []string
	}{
		{"tên lạ duy nhất", "tools:\n  - name: close_all_tickets\n" + body, []string{"close_all_tickets", "chưa cài", CommandOpenDiscrepancyTicket}},
		{"tên đúng cùng tên lạ", "tools:\n  - name: open_discrepancy_ticket\n" + body + "  - name: close_all_tickets\n" + body, []string{"close_all_tickets", "chưa cài"}},
		{"khác hoa thường", "tools:\n  - name: Open_Discrepancy_Ticket\n" + body, []string{"Open_Discrepancy_Ticket", "chưa cài"}},
		{"gom với lỗi khác", "tools:\n  - name: close_all_tickets\n    metrics: [issue_vs_measured]\n", []string{"close_all_tickets", "chưa cài", "capability"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tools, err := LoadTools(packWith(t, c.yaml), pol, cat)
			if err == nil || tools != nil {
				t.Fatalf("tên tool chưa cài phải làm nạp lỗi và không trả tập nào, được %v, %v", tools, err)
			}
			for _, w := range c.wantErr {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("lỗi %q thiếu %q", err.Error(), w)
				}
			}
		})
	}
}

func TestR4ValidBeforeR5WhenCaseTwoSameValid(t *testing.T) {
	w := newWorld(t)
	p := user("p-1", "director", "")
	wantDone(t, w.run(p, req(1160, "EX-03", day1)), false)
	strict := w.deps
	strict.Tool.MinAbsDiff = "100"
	pipe, err := New(strict)
	if err != nil {
		t.Fatal(err)
	}
	o := pipe.Run(context.Background(), p, req(1161, "EX-03", day1))
	wantFail(t, o, StatusFailed, ReasonNoDiscrepancy)
	assertSteps(t, o, "C5")
}

func TestC0TranDoDaiSubjectKey(t *testing.T) {
	good := req(1141, "EX-03", day1)
	for _, c := range []struct {
		name string
		key  string
		ok   bool
	}{
		{"đúng bằng trần", strings.Repeat("K", maxSubjectKeyBytes), true},
		{"hơn trần một byte", strings.Repeat("K", maxSubjectKeyBytes+1), false},
		{"ký tự nhiều byte vượt trần", strings.Repeat("Ể", maxSubjectKeyBytes/3+1), false},
		{"rất dài", strings.Repeat("K", 10000), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			r := good
			r.SubjectKey = c.key
			o := w.run(user("p-1", "director", ""), r)
			if c.ok {
				if o.Result.ReasonCode == ReasonInvalidRequest {
					t.Fatalf("khoá dài đúng bằng trần bị từ chối ở C0: %+v", o.Result)
				}
				return
			}
			wantFail(t, o, StatusFailed, ReasonInvalidRequest)
			if fmt.Sprint(o.Result.InvalidFields) != "[subject_key]" {
				t.Fatalf("invalid_fields = %v, muốn [subject_key]", o.Result.InvalidFields)
			}
			assertSteps(t, o, "C0")
			if len(o.Question) > 2*maxSubjectKeyBytes+120 {
				t.Errorf("câu hỏi chuẩn của lượt mang nguyên khoá dài: %d byte", len(o.Question))
			}
			for _, s := range o.Steps {
				for _, str := range s.Input {
					if len(str) > maxSubjectKeyBytes+40 {
						t.Errorf("bước %s ghi nguyên giá trị dài vào vết: %d byte", s.Code, len(str))
					}
				}
			}
		})
	}
}

func TestC3FieldDaiNoVaoTraceAndEcho(t *testing.T) {
	for _, c := range []struct {
		name  string
		field string
		with  func(*Request)
	}{
		{"metric dài", "metric", func(r *Request) { r.Metric = strings.Repeat("m", 10000) }},
		{"day dài", "day", func(r *Request) { r.Day = strings.Repeat("9", 10000) }},
		{"command_id dài", "command_id", func(r *Request) { r.CommandID = strings.Repeat("x", 5000) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := req(1142, "EX-03", day1)
			c.with(&r)
			pr := user("p-1", "director", "")
			o := newWorld(t).run(pr, r)
			if o.Result.ReasonCode != ReasonInvalidRequest || fmt.Sprint(o.Result.InvalidFields) != "["+c.field+"]" {
				t.Fatalf("muốn INVALID_REQUEST [%s], được %+v", c.field, o.Result)
			}

			if len(o.Question) > 700 || !utf8.ValidString(o.Question) {
				t.Errorf("Question mang nguyên giá trị dài hoặc UTF-8 hỏng: %d byte", len(o.Question))
			}

			for _, sl := range NewRecord(r, o, pr, fixedNow, testVersions, 0).Decision.Slots {
				if len(sl) > 200 || !utf8.ValidString(sl) {
					t.Errorf("Decision.Slots của vết bền mang nguyên giá trị dài hoặc UTF-8 hỏng: %d byte", len(sl))
				}
			}
			for _, s := range o.Steps {
				for _, str := range append(append([]string{}, s.Input...), s.Output...) {
					if len(str) > 200 {
						t.Errorf("bước %s ghi nguyên giá trị dài vào vết: %d byte", s.Code, len(str))
					}
				}
			}
		})
	}
	long := strings.Repeat("K", 126) + "ế" + "Z"
	got := echo(long)
	if !utf8.ValidString(got) || !strings.HasPrefix(got, strings.Repeat("K", 126)+"…") || !strings.HasSuffix(got, fmt.Sprintf("(%d byte)", len(long))) {
		t.Errorf("echo cắt sai ranh giới ký tự hoặc thiếu hậu tố độ dài: %q", got)
	}
	if got := echo(strings.Repeat("K", 128)); got != strings.Repeat("K", 128) {
		t.Errorf("128 byte phải giữ nguyên, được %q", got)
	}
	if got := echo(strings.Repeat("K", 129)); !strings.HasSuffix(got, "(129 byte)") || strings.Count(got, "K") != 128 {
		t.Errorf("129 byte phải cắt còn 128 kèm độ dài gốc, được %q", got)
	}
}

type readMutator struct {
	Store
	mut     func(*Stored)
	readErr error
}

func (m *readMutator) ReadBack(ctx context.Context, caller, commandID, ticketID string) (Stored, error) {
	if m.readErr != nil {
		return Stored{}, m.readErr
	}
	st, err := m.Store.ReadBack(ctx, caller, commandID, ticketID)
	if err == nil && m.mut != nil {
		m.mut(&st)
	}
	return st, err
}

type readRow struct {
	name string
	mut  func(*Stored)
	want string
}

func ticketFieldRows() []readRow {
	t := func(f func(*TicketRecord)) func(*Stored) { return func(s *Stored) { f(&s.Tickets[0]) } }
	return []readRow{
		{"id", t(func(r *TicketRecord) { r.ID = "ma-phieu-khac" }), "phiếu.id"},
		{"status", t(func(r *TicketRecord) { r.Status = "CLOSED" }), "phiếu.status"},
		{"entity_id", t(func(r *TicketRecord) { r.EntityID = "ma-thuc-the-khac" }), "phiếu.entity_id"},
		{"subject_key", t(func(r *TicketRecord) { r.SubjectKey = "EX-99" }), "phiếu.subject_key"},
		{"metric", t(func(r *TicketRecord) { r.Metric = "chi_so_khac" }), "phiếu.metric"},
		{"day", t(func(r *TicketRecord) { r.Day = "2026-10-01" }), "phiếu.day"},
		{"left.metric", t(func(r *TicketRecord) { r.Left.Metric = "khac" }), "phiếu.left"},
		{"left.value", t(func(r *TicketRecord) { r.Left.Value = "1" }), "phiếu.left"},
		{"left.unit", t(func(r *TicketRecord) { r.Left.Unit = "kg" }), "phiếu.left"},
		{"right.metric", t(func(r *TicketRecord) { r.Right.Metric = "khac" }), "phiếu.right"},
		{"right.value", t(func(r *TicketRecord) { r.Right.Value = "1" }), "phiếu.right"},
		{"right.unit", t(func(r *TicketRecord) { r.Right.Unit = "kg" }), "phiếu.right"},
		{"diff", t(func(r *TicketRecord) { r.Diff = "999" }), "phiếu.diff"},
		{"approx", t(func(r *TicketRecord) { r.Approx = !r.Approx }), "phiếu.approx"},
		{"formula", t(func(r *TicketRecord) { r.Formula = "cong-thuc-khac" }), "phiếu.formula"},
		{"evidence: thiếu một mục", t(func(r *TicketRecord) { r.Evidence = r.Evidence[:len(r.Evidence)-1] }), "phiếu.evidence"},
		{"evidence: lệch giá trị", t(func(r *TicketRecord) { r.Evidence[0].Value += "1" }), "phiếu.evidence"},
		{"evidence: lệch hạng thẩm quyền", t(func(r *TicketRecord) { r.Evidence[0].Authority++ }), "phiếu.evidence"},
		{"created_by", t(func(r *TicketRecord) { r.CreatedBy = "nguoi-khac" }), "phiếu.created_by"},
		{"pack_version", t(func(r *TicketRecord) { r.PackVersion = "pack-khac" }), "phiếu.pack_version"},
		{"code_version", t(func(r *TicketRecord) { r.CodeVersion = "code-khac" }), "phiếu.code_version"},
		{"command_id", t(func(r *TicketRecord) { r.CommandID = cmdID(999) }), "phiếu.command_id"},
	}
}

func bookkeepingRows(msgNoLine, msgTwoLines, msgField string) []readRow {
	ledgerRowsErr := func(f func(*LedgerRecord)) func(*Stored) { return func(s *Stored) { f(&s.Ledger[0]) } }
	return []readRow{
		{"sổ lệnh: thiếu dòng", func(s *Stored) { s.Ledger = nil }, msgNoLine},
		{"sổ lệnh: thừa dòng", func(s *Stored) { s.Ledger = append(s.Ledger, s.Ledger[0]) }, msgTwoLines},
		{"sổ lệnh: lệch người gọi", ledgerRowsErr(func(l *LedgerRecord) { l.Caller = "nguoi-khac" }), msgField},
		{"sổ lệnh: lệch command_id", ledgerRowsErr(func(l *LedgerRecord) { l.CommandID = cmdID(999) }), msgField},
		{"sổ lệnh: lệch vân tay", ledgerRowsErr(func(l *LedgerRecord) { l.Fingerprint = "van-tay-khac" }), msgField},
		{"sổ lệnh: lệch mã phiếu", ledgerRowsErr(func(l *LedgerRecord) { l.TicketID = "ma-phieu-khac" }), msgField},
		{"phiếu: không thấy", func(s *Stored) { s.Tickets = nil }, "phiếu: có 0 dòng"},
		{"phiếu: thấy hai dòng", func(s *Stored) { s.Tickets = append(s.Tickets, s.Tickets[0]) }, "phiếu: có 2 dòng"},
		{"audit EXECUTED: không thấy", func(s *Stored) { s.Executed = nil }, "audit EXECUTED: không thấy"},
		{"audit EXECUTED: của phiếu khác", func(s *Stored) { s.Executed[0].TicketID = "ma-phieu-khac" }, "audit EXECUTED: không thấy"},
		{"audit EXECUTED: kết cục khác", func(s *Stored) { s.Executed[0].Outcome = AuditReplayed }, "audit EXECUTED: không thấy"},
	}
}

func readWorld(t *testing.T) (*world, *readMutator) {
	t.Helper()
	m := &readMutator{}
	w := newWorld(t, func(d *Deps) { m.Store, d.Store = d.Store, m })
	return w, m
}

func TestReplayTicketEachLechValidSingleForThenVerifyMismatch(t *testing.T) {
	rows := append(ticketFieldRows(), bookkeepingRows("sổ lệnh: có 0 dòng", "sổ lệnh: có 2 dòng", "sổ lệnh: lệch trường")...)
	t.Run("đối chứng: không lệch gì thì DONE", func(t *testing.T) {
		w, _ := readWorld(t)
		wantDone(t, w.run(user("p-1", "director", ""), req(1000, "EX-03", day1)), false)
	})
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			w, m := readWorld(t)
			m.mut = row.mut
			o := w.run(user("p-1", "director", ""), req(1001, "EX-03", day1))
			wantFail(t, o, StatusUnknown, ReasonVerifyMismatch)
			assertSteps(t, o, "C7")
			if got := o.Steps[stVerify].Output[0]; got != "mismatch="+row.want {
				t.Fatalf("C7 phải nêu đúng một chỗ lệch %q, được %q", "mismatch="+row.want, got)
			}
			w.check(tenantA, want{tickets: 1, ledger: 1, executed: 1, verifyFailed: 1})
		})
	}
}

func replayRows() []readRow {
	t := func(f func(*TicketRecord)) func(*Stored) { return func(s *Stored) { f(&s.Tickets[0]) } }
	const msgTicket = "phiếu: lệch so với yêu cầu đã phát lại"
	rows := []readRow{
		{"phiếu: mã khác dòng sổ lệnh", t(func(r *TicketRecord) { r.ID = "ma-phieu-khac" }), msgTicket},
		{"phiếu: trạng thái", t(func(r *TicketRecord) { r.Status = "CLOSED" }), msgTicket},
		{"phiếu: subject_key", t(func(r *TicketRecord) { r.SubjectKey = "EX-99" }), msgTicket},
		{"phiếu: metric", t(func(r *TicketRecord) { r.Metric = "chi_so_khac" }), msgTicket},
		{"phiếu: day", t(func(r *TicketRecord) { r.Day = "2026-10-01" }), msgTicket},
		{"phiếu: command_id", t(func(r *TicketRecord) { r.CommandID = cmdID(999) }), msgTicket},
		{"phiếu: người tạo", t(func(r *TicketRecord) { r.CreatedBy = "nguoi-khac" }), msgTicket},
	}
	const msgLedger = "sổ lệnh: không còn như lúc tra"
	return append(rows, bookkeepingRows(msgLedger, msgLedger, msgLedger)...)
}

func TestReplayWhenReplayLechValidSingleForThenVerifyMismatch(t *testing.T) {
	p, r := user("p-1", "director", ""), req(1002, "EX-03", day1)
	t.Run("đối chứng: không lệch gì thì phát lại DONE", func(t *testing.T) {
		w, _ := readWorld(t)
		wantDone(t, w.run(p, r), false)
		wantDone(t, w.run(p, r), true)
	})
	for _, row := range replayRows() {
		t.Run(row.name, func(t *testing.T) {
			w, m := readWorld(t)
			wantDone(t, w.run(p, r), false)
			m.mut = row.mut
			o := w.run(p, r)
			wantFail(t, o, StatusUnknown, ReasonVerifyMismatch)
			if got := o.Steps[stVerify].Output[0]; got != "mismatch="+row.want {
				t.Fatalf("C7 phải nêu đúng một chỗ lệch %q, được %q", "mismatch="+row.want, got)
			}
			w.check(tenantA, want{tickets: 1, ledger: 1, executed: 1, verifyFailed: 1})
		})
	}
}

func twoMetricCatalog(t *testing.T) *sourceoftruth.Catalog {
	t.Helper()
	cat, err := sourceoftruth.Compile(
		[]sourceoftruth.MetricDef{
			{ID: "issued_fuel", Label: "Lượng xuất", Unit: "L", EntityTypes: []string{"equipment"}, Tolerance: "10",
				Sources: []sourceoftruth.SourceRank{{Type: "warehouse_slip", Authority: 1}, {Type: "erp", Authority: 2}, {Type: "excel_summary", Authority: 2}}},
			{ID: "measured_consumption", Label: "Lượng đo", Unit: "L", EntityTypes: []string{"equipment"},
				Sources: []sourceoftruth.SourceRank{{Type: "fuel_sensor", Authority: 1}}},
		},
		[]sourceoftruth.DerivedDef{
			{ID: "issue_vs_measured", Label: "Chênh lệch", Op: "subtract", Left: "issued_fuel", Right: "measured_consumption"},
			{ID: "measured_vs_issue", Label: "Chênh lệch ngược", Op: "subtract", Left: "measured_consumption", Right: "issued_fuel"},
		},
		func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func TestSameKeyDifferentMetricIsKeyValidAgain(t *testing.T) {
	w := newWorld(t, func(d *Deps) {
		d.Catalog = twoMetricCatalog(t)
		d.Tool.Metrics = []string{"issue_vs_measured", "measured_vs_issue"}
	})
	p := user("p-1", "director", "")
	first := Request{CommandID: cmdID(1003), SubjectKey: "EX-03", Metric: "issue_vs_measured", Day: day1}
	second := first
	second.Metric = "measured_vs_issue"
	if tk := wantDone(t, w.run(p, first), false); tk.Diff != "68" {
		t.Fatalf("chênh lệch của chỉ số thứ nhất = %q, muốn 68", tk.Diff)
	}
	o := w.run(p, second)
	wantFail(t, o, StatusFailed, ReasonIdempotencyKeyReused)
	assertSteps(t, o, "C4b")
	w.check(tenantA, want{tickets: 1, ledger: 1, executed: 1, refused: 1})
	third := second
	third.CommandID = cmdID(1004)
	if tk := wantDone(t, w.run(p, third), false); tk.Diff != "-68" || tk.Metric != "measured_vs_issue" {
		t.Fatalf("phiếu của chỉ số thứ hai sai: %+v", tk)
	}
	w.check(tenantA, want{tickets: 2, ledger: 2, executed: 2, refused: 1})
}

func TestStillTayPhanBietTungFieldOfNoiValid(t *testing.T) {
	base := Request{SubjectKey: "EX-03", Metric: "issue_vs_measured", Day: day1}
	seen := map[string]string{fingerprint(base): "gốc"}
	for name, r := range map[string]Request{
		"khác máy":       {SubjectKey: "EX-04", Metric: "issue_vs_measured", Day: day1},
		"khác chỉ số":    {SubjectKey: "EX-03", Metric: "measured_vs_issue", Day: day1},
		"khác ngày":      {SubjectKey: "EX-03", Metric: "issue_vs_measured", Day: day2},
		"dồn hai trường": {SubjectKey: "EX-03issue_vs_measured", Metric: "", Day: day1},
	} {
		fp := fingerprint(r)
		if prev, dup := seen[fp]; dup {
			t.Errorf("vân tay của %q trùng %q", name, prev)
		}
		seen[fp] = name
	}
	other := base
	other.CommandID = cmdID(1005)
	if fingerprint(other) != fingerprint(base) {
		t.Errorf("vân tay không gồm command_id (§6.2)")
	}
}

func TestGhimTextOfTableCodeLyDoSection24(t *testing.T) {
	rows := []struct {
		code                string
		status, fault, retr string
	}{
		{"INVALID_REQUEST", "FAILED", "input", "fix_request"},
		{"IDEMPOTENCY_KEY_REUSED", "FAILED", "input", "fix_request"},
		{"PERMISSION_DENIED", "FAILED", "policy", "none"},
		{"INSUFFICIENT_EVIDENCE", "FAILED", "data", "later"},
		{"HUMAN_REVIEW_REQUIRED", "FAILED", "data", "later"},
		{"NO_DISCREPANCY", "FAILED", "data", "none"},
		{"DUPLICATE_OPEN_TICKET", "FAILED", "data", "none"},
		{"STORE_UNAVAILABLE", "FAILED", "infra:postgres", "same_key"},
		{"COMMIT_UNKNOWN", "UNKNOWN", "infra:postgres", "same_key"},
		{"READBACK_UNAVAILABLE", "UNKNOWN", "infra:postgres", "same_key"},
		{"VERIFY_MISMATCH", "UNKNOWN", "code", "none"},
		{"INTERNAL_ERROR", "FAILED", "code", "none"},
	}
	if len(rows) != len(reasons) {
		t.Fatalf("bảng §2.4 có %d mã, mã nguồn có %d", len(rows), len(reasons))
	}
	for _, row := range rows {
		got, ok := reasons[ReasonCode(row.code)]
		if !ok {
			t.Errorf("thiếu mã %s", row.code)
			continue
		}
		if string(got.status) != row.status || got.fault != row.fault || string(got.retry) != row.retr {
			t.Errorf("%s: được status=%q fault=%q retry=%q, muốn %q %q %q", row.code, got.status, got.fault, got.retry, row.status, row.fault, row.retr)
		}
	}
	if string(StatusDone) != "DONE" || string(StatusUnknown) != "UNKNOWN" || string(StatusFailed) != "FAILED" {
		t.Errorf("ba trị status của §2.3 sai chữ: %q %q %q", StatusDone, StatusUnknown, StatusFailed)
	}
	for r, lit := range map[Retry]string{RetryNone: "none", RetrySameKey: "same_key", RetryFixRequest: "fix_request", RetryLater: "later"} {
		if string(r) != lit {
			t.Errorf("retry %q khác chữ %q của §2.3", r, lit)
		}
	}
	if CommandOpenDiscrepancyTicket != "open_discrepancy_ticket" || TicketOpen != "OPEN" || CapMetricsRead != "metrics.read" {
		t.Errorf("tên lệnh, trạng thái phiếu hoặc capability đọc sai chữ")
	}
}

func TestCodeEvidenceOfOutcomeNoValidSharedArrayWithStepC5(t *testing.T) {
	w := newWorld(t)
	o := w.run(user("p-1", "director", ""), req(1006, "EX-03", day1))
	wantDone(t, o, false)
	c5, c7 := o.Steps[stRules].Evidence, o.Steps[stVerify].Evidence
	if len(c5) == 0 || len(o.Evidence) == 0 || len(c7) == 0 {
		t.Fatalf("lượt DONE phải mang mã bằng chứng ở Outcome, C5 và C7: %v / %v / %v", o.Evidence, c5, c7)
	}
	if &o.Evidence[0] == &c5[0] || &o.Evidence[0] == &c7[0] || &c5[0] == &c7[0] {
		t.Fatalf("các mảng mã bằng chứng dùng chung mảng nền")
	}
	if !slices.Equal(o.Evidence, c5) || !slices.Equal(o.Evidence, c7) {
		t.Fatalf("nội dung phải bằng nhau: %v / %v / %v", o.Evidence, c5, c7)
	}
}

func TestQ11PermissionAndScopeSameSingleRole(t *testing.T) {
	for _, c := range []struct {
		name  string
		extra []string
		role  string
		key   string
		real  string
		ok    string
	}{
		{"vai có quyền phạm vi hẹp + vai phạm vi rộng chỉ đọc số liệu", []string{"metrics.read"}, "project_manager", "EX-09", "thực thể ngoài phạm vi của người gọi", "EX-03"},
		{"vai có quyền phạm vi hẹp + vai phạm vi rộng không capability", nil, "project_manager", "EX-09", "thực thể ngoài phạm vi của người gọi", "EX-03"},
		{"vai chỉ có tickets.create + vai chỉ có metrics.read", []string{"tickets.create"}, "site_engineer", "EX-03", "thiếu capability metrics.read trên cùng vai có tickets.create", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, func(d *Deps) { d.Policy.SetRole("rong", routerRole(c.extra...)) })
			pr := user("p-hai-vai", c.role, "PRJ-A")
			pr.Roles = append(pr.Roles, "rong")
			o := w.run(pr, req(60, c.key, day1))
			wantFail(t, o, StatusFailed, ReasonPermissionDenied)
			assertSteps(t, o, "C4")
			w.check(tenantA, want{refused: 1})
			if got := w.store.audits(tenantA, AuditRefused, ReasonPermissionDenied, "p-hai-vai"); len(got) != 1 || got[0].ReasonDetail != c.real {
				t.Fatalf("lý do thật ở audit: muốn %q, được %+v", c.real, got)
			}
			if c.ok != "" {
				wantDone(t, w.run(pr, req(61, c.ok, day1)), false)
			}
		})
	}
}
