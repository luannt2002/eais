package main

import (
	"html/template"
	"os"
	"slices"
	"strings"
)

const loginPageHTML = `<!doctype html>
<html lang="vi">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>Enterprise SSO — Đăng nhập</title>
  <style>
    body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f8fafc;font-family:system-ui,-apple-system,sans-serif;color:#0f172a;padding:16px}
    .card{width:100%;max-width:440px;background:#fff;border:1px solid #e2e8f0;border-radius:12px;padding:28px;box-shadow:0 1px 3px rgba(15,23,42,.06)}
    h1{margin:0 0 6px;font-size:18px}
    p.sub{margin:0 0 18px;font-size:13px;color:#64748b}
    label{display:block;font-size:12px;font-weight:600;color:#334155;margin:12px 0 6px}
    input[type=text],input[type=password]{width:100%;box-sizing:border-box;padding:10px 12px;border:1px solid #cbd5e1;border-radius:8px;font-size:14px}
    .remember{display:flex;align-items:center;gap:8px;margin-top:14px;font-size:13px;font-weight:400;color:#475569;cursor:pointer;user-select:none}
    .remember input{width:auto;margin:0}
    button.primary{margin-top:16px;width:100%;padding:10px 14px;border:0;border-radius:8px;background:#2563eb;color:#fff;font-size:14px;font-weight:600;cursor:pointer}
    button.primary:hover{background:#1d4ed8}
    .err{margin-bottom:14px;padding:10px 12px;border-radius:8px;background:#fef2f2;border:1px solid #fecaca;color:#b91c1c;font-size:13px}
    .acct-box{margin-top:20px;padding-top:16px;border-top:1px solid #e2e8f0}
    .acct-title{font-size:12px;font-weight:600;color:#475569;margin:0 0 10px}
    .acct-list{display:flex;flex-direction:column;gap:8px}
    .acct-item{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 10px;border:1px solid #e2e8f0;border-radius:8px;background:#f8fafc;font-size:12px}
    .acct-meta{min-width:0}
    .acct-name{font-weight:600;color:#0f172a}
    .acct-sub{color:#64748b;font-family:monospace;font-size:11px}
    .acct-btn{padding:6px 10px;border:1px solid #cbd5e1;border-radius:6px;background:#fff;color:#0f172a;font-size:12px;font-weight:500;cursor:pointer;white-space:nowrap}
    .acct-btn:hover{background:#eff6ff;border-color:#93c5fd;color:#1d4ed8}
  </style>
</head>
<body>
  <div class="card">
    <h1>Cổng Đăng Nhập Doanh Nghiệp (SSO)</h1>
    <p class="sub">Xác thực OIDC PKCE để truy cập EAIS</p>
    {{if .Error}}<div class="err">{{.Error}}</div>{{end}}
    <form method="POST" action="/authorize">
      <input type="hidden" name="redirect_uri" value="{{.RedirectURI}}" />
      <input type="hidden" name="state" value="{{.State}}" />
      <input type="hidden" name="code_challenge" value="{{.CodeChallenge}}" />
      <input type="hidden" name="code_challenge_method" value="{{.CodeChallengeMethod}}" />
      <label for="username">Tên đăng nhập</label>
      <input id="username" name="username" type="text" value="{{.Username}}" autocomplete="username" required autofocus />
      <label for="password">Mật khẩu</label>
      <input id="password" name="password" type="password" autocomplete="current-password" required />
      <label class="remember">
        <input type="checkbox" name="remember_me" value="1" checked />
        Ghi nhớ đăng nhập trên trình duyệt này
      </label>
      <button class="primary" type="submit">Đăng nhập</button>
    </form>
    {{if .Accounts}}
    <div class="acct-box">
      <p class="acct-title">Tài khoản theo Tenant trên SSO Portal ({{len .Accounts}})</p>
      <div class="acct-list">
        {{range .Accounts}}
        <div class="acct-item">
          <div class="acct-meta">
            <div class="acct-name">{{.DisplayName}} <span class="acct-sub">({{.Username}})</span></div>
            <div class="acct-sub">Tenant: {{.TenantID}} · sub: {{.Subject}}</div>
          </div>
          {{if $.QuickLogin}}
          <form method="POST" action="/authorize" style="margin:0">
            <input type="hidden" name="redirect_uri" value="{{$.RedirectURI}}" />
            <input type="hidden" name="state" value="{{$.State}}" />
            <input type="hidden" name="code_challenge" value="{{$.CodeChallenge}}" />
            <input type="hidden" name="code_challenge_method" value="{{$.CodeChallengeMethod}}" />
            <input type="hidden" name="remember_me" value="1" />
            <input type="hidden" name="quick_user" value="{{.Username}}" />
            <button class="acct-btn" type="submit">Chọn đăng nhập</button>
          </form>
          {{else}}
          <button class="acct-btn" type="button" onclick="document.getElementById('username').value='{{.Username}}';document.getElementById('password').focus();">Điền user</button>
          {{end}}
        </div>
        {{end}}
      </div>
    </div>
    {{end}}
  </div>
</body>
</html>`

var loginTmpl = template.Must(template.New("login").Parse(loginPageHTML))

type loginAccountView struct {
	Username    string
	TenantID    string
	DisplayName string
	Subject     string
}

type loginView struct {
	RedirectURI         string
	State               string
	CodeChallenge       string
	CodeChallengeMethod string
	Username            string
	Error               string
	QuickLogin          bool
	Accounts            []loginAccountView
}

func (p *portalServer) accountViews() []loginAccountView {
	out := make([]loginAccountView, 0, len(p.cfg.Users))
	for _, u := range p.cfg.Users {
		name := strings.TrimSpace(u.DisplayName)
		if name == "" {
			name = u.Username
		}
		tid := strings.TrimSpace(u.TenantID)
		if tid == "" {
			tid = "(mặc định)"
		}
		out = append(out, loginAccountView{Username: u.Username, TenantID: tid, DisplayName: name, Subject: u.Subject})
	}
	slices.SortFunc(out, func(a, b loginAccountView) int {
		if c := strings.Compare(a.TenantID, b.TenantID); c != 0 {
			return c
		}
		return strings.Compare(a.Username, b.Username)
	})
	return out
}

func (p *portalServer) quickLoginEnabled() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("EAIS_ENV")))
	if env == "prod" || env == "production" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("SSO_ENABLE_QUICK_LOGIN")), "true") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("EAIS_QUICK_LOGIN")), "true")
}
