package approvals

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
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

type ConfirmBinding struct {
	Tenant, User, Action string
	Params               map[string]any
}

type ConfirmEvent struct {
	Kind   string
	Tenant string
	User   string
	Action string
	At     time.Time
}

type TokenRecord struct {
	Tenant, Nonce, User, Action string
	Expires                     time.Time
}

type TokenStore interface {
	Put(ctx context.Context, rec TokenRecord) error
	Consume(ctx context.Context, tenant, nonce string) (TokenRecord, error)
}

type TokenMemoryStore struct {
	mu   sync.Mutex
	m    map[string]*memEntry
	used map[string]struct{}
	now  func() time.Time
}

type memEntry struct{ rec TokenRecord }

func NewTokenMemoryStore() *TokenMemoryStore {
	return &TokenMemoryStore{m: map[string]*memEntry{}, used: map[string]struct{}{}, now: time.Now}
}

func (s *TokenMemoryStore) Put(_ context.Context, rec TokenRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	nowFn := s.now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	if len(s.m) >= 256 {
		for k, e := range s.m {
			if !e.rec.Expires.IsZero() && now.After(e.rec.Expires) {
				delete(s.m, k)
				delete(s.used, k)
			}
		}
	}
	s.m[rec.Tenant+"\x00"+rec.Nonce] = &memEntry{rec: rec}
	return nil
}

func (s *TokenMemoryStore) Consume(_ context.Context, tenant, nonce string) (TokenRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := tenant + "\x00" + nonce
	e, ok := s.m[k]
	if _, alreadyUsed := s.used[k]; !ok || alreadyUsed {
		return TokenRecord{}, ErrUnknown
	}
	s.used[k] = struct{}{}
	return e.rec, nil
}

type ConfirmService struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
	audit  func(ConfirmEvent)
	store  TokenStore
}

func NewConfirmService(secret []byte, ttl time.Duration, now func() time.Time, audit func(ConfirmEvent)) (*ConfirmService, error) {
	st := NewTokenMemoryStore()
	if now != nil {
		st.now = now
	}
	return NewConfirmServiceWithStore(secret, ttl, now, audit, st)
}

func NewConfirmServiceWithStore(secret []byte, ttl time.Duration, now func() time.Time, audit func(ConfirmEvent), store TokenStore) (*ConfirmService, error) {
	if len(secret) < 32 {
		return nil, ErrWeakSecret
	}
	if store == nil {
		return nil, errors.New("confirmtoken: thiếu store")
	}
	if now == nil {
		now = time.Now
	}
	if audit == nil {
		audit = func(ConfirmEvent) {}
	}
	return &ConfirmService{secret: append([]byte(nil), secret...), ttl: ttl, now: now, audit: audit, store: store}, nil
}

func canonical(r ConfirmBinding, nonce string, exp int64) ([]byte, error) {
	return json.Marshal(map[string]any{"t": r.Tenant, "u": r.User, "a": r.Action, "p": r.Params, "n": nonce, "e": exp})
}

func (s *ConfirmService) sign(r ConfirmBinding, nonce string, exp int64) (string, error) {
	c, err := canonical(r, nonce, exp)
	if err != nil {
		return "", err
	}
	h := hmac.New(sha256.New, s.secret)
	h.Write(c)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *ConfirmService) Issue(ctx context.Context, r ConfirmBinding) (string, time.Time, error) {
	if r.Tenant == "" || r.User == "" || r.Action == "" {
		return "", time.Time{}, ErrContext
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, err
	}
	nonce := base64.RawURLEncoding.EncodeToString(b)
	exp := s.now().Add(s.ttl)
	sig, err := s.sign(r, nonce, exp.Unix())
	if err != nil {
		return "", time.Time{}, err
	}
	if err := s.store.Put(ctx, TokenRecord{Tenant: r.Tenant, Nonce: nonce, User: r.User, Action: r.Action, Expires: exp}); err != nil {
		return "", time.Time{}, err
	}
	s.audit(ConfirmEvent{Kind: "issued", Tenant: r.Tenant, User: r.User, Action: r.Action, At: s.now()})
	return nonce + "." + strconv.FormatInt(exp.Unix(), 10) + "." + sig, exp, nil
}

func (s *ConfirmService) Redeem(ctx context.Context, token string, r ConfirmBinding) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ErrMalformed
	}
	nonce, expStr, sig := parts[0], parts[1], parts[2]
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || exp <= 0 {
		return ErrMalformed
	}
	rec, err := s.store.Consume(ctx, r.Tenant, nonce)
	if err != nil {
		if errors.Is(err, ErrUnknown) {
			s.audit(ConfirmEvent{Kind: "rejected_replay", Tenant: r.Tenant, User: r.User, Action: r.Action, At: s.now()})
		}
		return err
	}
	if rec.User != r.User || rec.Action != r.Action {
		return ErrContext
	}
	if !s.now().Before(rec.Expires) || exp != rec.Expires.Unix() {
		s.audit(ConfirmEvent{Kind: "rejected_expired", Tenant: r.Tenant, User: r.User, Action: r.Action, At: s.now()})
		return ErrExpired
	}
	want, err := s.sign(r, nonce, exp)
	if err != nil {
		return err
	}
	if !hmac.Equal([]byte(want), []byte(sig)) {
		s.audit(ConfirmEvent{Kind: "rejected_params_changed", Tenant: r.Tenant, User: r.User, Action: r.Action, At: s.now()})
		return ErrParamsChanged
	}
	s.audit(ConfirmEvent{Kind: "redeemed", Tenant: r.Tenant, User: r.User, Action: r.Action, At: s.now()})
	return nil
}

func (s *ConfirmService) ConfirmAndExecute(ctx context.Context, token string, r ConfirmBinding, fn func(context.Context) error) error {
	if fn == nil {
		return errors.New("confirmtoken: thiếu hàm thực thi")
	}
	if err := s.Redeem(ctx, token, r); err != nil {
		return err
	}
	return fn(ctx)
}
