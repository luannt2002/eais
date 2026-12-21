package confirmtoken

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

var (
	ErrWeakSecret    = errors.New("confirmtoken: secret phải >= 32 byte")
	ErrMalformed     = errors.New("confirmtoken: token sai định dạng")
	ErrUnknown       = errors.New("confirmtoken: token không tồn tại hoặc đã dùng")
	ErrExpired       = errors.New("confirmtoken: token hết hạn")
	ErrParamsChanged = errors.New("confirmtoken: tham số đã đổi — cần xác nhận lại")
	ErrContext       = errors.New("confirmtoken: sai tenant/user/action")
)

type Binding struct {
	Tenant, User, Action string
	Params               map[string]any
}

type Event struct {
	Kind   string
	Tenant string
	User   string
	Action string
	At     time.Time
}

type record struct {
	tenant, user, action string
	expires              time.Time
	used                 bool
}

type Service struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
	audit  func(Event)
	mu     sync.Mutex
	m      map[string]*record
}

func New(secret []byte, ttl time.Duration, now func() time.Time, audit func(Event)) (*Service, error) {
	if len(secret) < 32 {
		return nil, ErrWeakSecret
	}
	if now == nil {
		now = time.Now
	}
	if audit == nil {
		audit = func(Event) {}
	}
	return &Service{secret: append([]byte(nil), secret...), ttl: ttl, now: now, audit: audit, m: map[string]*record{}}, nil
}

func canonical(r Binding, nonce string, exp int64) ([]byte, error) {
	return json.Marshal(map[string]any{"t": r.Tenant, "u": r.User, "a": r.Action, "p": r.Params, "n": nonce, "e": exp})
}

func (s *Service) sign(r Binding, nonce string, exp int64) (string, error) {
	c, err := canonical(r, nonce, exp)
	if err != nil {
		return "", err
	}
	h := hmac.New(sha256.New, s.secret)
	h.Write(c)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Service) Issue(r Binding) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	nonce := base64.RawURLEncoding.EncodeToString(b)
	exp := s.now().Add(s.ttl)
	sig, err := s.sign(r, nonce, exp.Unix())
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.m[nonce] = &record{tenant: r.Tenant, user: r.User, action: r.Action, expires: exp}
	s.mu.Unlock()
	s.audit(Event{Kind: "issued", Tenant: r.Tenant, User: r.User, Action: r.Action, At: s.now()})
	return nonce + "." + itoa(exp.Unix()) + "." + sig, nil
}

func (s *Service) Redeem(token string, r Binding) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ErrMalformed
	}
	nonce, expStr, sig := parts[0], parts[1], parts[2]
	exp, ok := atoi(expStr)
	if !ok {
		return ErrMalformed
	}
	s.mu.Lock()
	rec, found := s.m[nonce]
	if !found || rec.used {
		s.mu.Unlock()
		s.audit(Event{Kind: "rejected_replay", Tenant: r.Tenant, User: r.User, Action: r.Action, At: s.now()})
		return ErrUnknown
	}
	rec.used = true
	s.mu.Unlock()

	if rec.tenant != r.Tenant || rec.user != r.User || rec.action != r.Action {
		return ErrContext
	}
	if !s.now().Before(rec.expires) || exp != rec.expires.Unix() {
		s.audit(Event{Kind: "rejected_expired", Tenant: r.Tenant, User: r.User, Action: r.Action, At: s.now()})
		return ErrExpired
	}
	want, err := s.sign(r, nonce, exp)
	if err != nil {
		return err
	}
	if !hmac.Equal([]byte(want), []byte(sig)) {
		s.audit(Event{Kind: "rejected_params_changed", Tenant: r.Tenant, User: r.User, Action: r.Action, At: s.now()})
		return ErrParamsChanged
	}
	s.audit(Event{Kind: "redeemed", Tenant: r.Tenant, User: r.User, Action: r.Action, At: s.now()})
	return nil
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func atoi(s string) (int64, bool) {
	if s == "" || len(s) > 18 {
		return 0, false
	}
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return n, true
}
