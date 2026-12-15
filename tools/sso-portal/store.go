package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type UserAccount struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	Subject     string `json:"sub"`
	TenantID    string `json:"tenant_id,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
}

type authCodeRecord struct {
	Subject       string
	TenantID      string
	RedirectURI   string
	CodeChallenge string
	RememberMe    bool
	ExpiresAt     time.Time
}

type portalConfig struct {
	ListenAddr     string
	SigningKey     []byte
	Issuer         string
	Audience       string
	TokenTTL       time.Duration
	AllowedOrigins map[string]bool
	Users          map[string]UserAccount
}

type codeStore struct {
	mu    sync.Mutex
	codes map[string]authCodeRecord
	now   func() time.Time
}

func newCodeStore(now func() time.Time) *codeStore {
	if now == nil {
		now = time.Now
	}
	return &codeStore{codes: map[string]authCodeRecord{}, now: now}
}

func (c *codeStore) issue(rec authCodeRecord) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	code := base64.RawURLEncoding.EncodeToString(buf)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for k, v := range c.codes {
		if now.After(v.ExpiresAt) {
			delete(c.codes, k)
		}
	}
	rec.ExpiresAt = now.Add(60 * time.Second)
	c.codes[code] = rec
	return code, nil
}

func (c *codeStore) consume(code, redirectURI, verifier string) (authCodeRecord, error) {
	c.mu.Lock()
	rec, ok := c.codes[code]
	if ok {
		delete(c.codes, code)
	}
	c.mu.Unlock()
	if !ok || c.now().After(rec.ExpiresAt) {
		return authCodeRecord{}, errors.New("invalid or expired authorization code")
	}
	if rec.RedirectURI != redirectURI {
		return authCodeRecord{}, errors.New("redirect_uri mismatch")
	}
	sum := sha256.Sum256([]byte(verifier))
	got := base64.RawURLEncoding.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(got), []byte(rec.CodeChallenge)) != 1 {
		return authCodeRecord{}, errors.New("pkce code_verifier mismatch")
	}
	return rec, nil
}

func parseUsersJSON(raw []byte, source string) (map[string]UserAccount, error) {
	var list []UserAccount
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("parse %s: %w", source, err)
	}
	out := make(map[string]UserAccount, len(list))
	for _, u := range list {
		uname := strings.TrimSpace(u.Username)
		if uname == "" || u.Password == "" || strings.TrimSpace(u.Subject) == "" {
			return nil, fmt.Errorf("invalid user entry in %s: username, password, sub are required", source)
		}
		u.Username = uname
		u.Subject = strings.TrimSpace(u.Subject)
		u.TenantID = strings.TrimSpace(u.TenantID)
		out[strings.ToLower(uname)] = u
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s contains no users", source)
	}
	return out, nil
}

func loadUsersFile(path string) (map[string]UserAccount, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read SSO_USERS_FILE: %w", err)
	}
	return parseUsersJSON(raw, "SSO_USERS_FILE")
}

func loadUsersFromEnv(getenv func(string) string) (map[string]UserAccount, error) {
	if usersFile := strings.TrimSpace(getenv("SSO_USERS_FILE")); usersFile != "" {
		return loadUsersFile(usersFile)
	}
	if usersJSON := strings.TrimSpace(getenv("SSO_USERS_JSON")); usersJSON != "" {
		return parseUsersJSON([]byte(usersJSON), "SSO_USERS_JSON")
	}
	user := strings.TrimSpace(getenv("SSO_SEED_ADMIN_USER"))
	pass := getenv("SSO_SEED_ADMIN_PASSWORD")
	if user != "" || pass != "" {
		if user == "" || pass == "" {
			return nil, errors.New("both SSO_SEED_ADMIN_USER and SSO_SEED_ADMIN_PASSWORD are required")
		}
		sub := strings.TrimSpace(getenv("SSO_SEED_ADMIN_SUB"))
		if sub == "" {
			sub = user
		}
		name := strings.TrimSpace(getenv("SSO_SEED_ADMIN_NAME"))
		if name == "" {
			name = "EAIS Admin"
		}
		acct := UserAccount{
			Username:    user,
			Password:    pass,
			Subject:     sub,
			TenantID:    strings.TrimSpace(getenv("SSO_SEED_ADMIN_TENANT")),
			DisplayName: name,
		}
		return map[string]UserAccount{strings.ToLower(user): acct}, nil
	}
	return nil, errors.New("configure SSO_USERS_FILE, SSO_USERS_JSON, or SSO_SEED_ADMIN_USER + SSO_SEED_ADMIN_PASSWORD")
}

func originOf(rawURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("invalid url")
	}
	return u.Scheme + "://" + u.Host, nil
}

func verifyPassword(expected, provided string) bool {
	return subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) == 1
}

func signHS256JWT(secret []byte, claims map[string]any) (string, error) {
	hdrJSON, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	payJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(payJSON)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sig, nil
}
