import base64, hashlib, json, os, secrets, urllib.error, urllib.parse, urllib.request, uuid

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
STATE = os.environ.get("EAIS_UAT_DIR", os.path.join(ROOT, ".uat"))
API = os.environ.get("EAIS_UAT_API", "http://127.0.0.1:8080")
SSO = os.environ.get("EAIS_UAT_SSO", "http://127.0.0.1:4174")
CALLBACK = os.environ.get("EAIS_UAT_CALLBACK", "http://127.0.0.1:5173/auth/callback")
DEFAULT_CFG = os.path.join(os.path.dirname(__file__), "bot.example.json")
DOMAIN = "uat-human.local"
ACCOUNTS = {
    "root": {"sub": "u-uat-root", "roles": ["admin", "approver", "auditor", "director"]},
    "reviewer": {"sub": "u-uat-reviewer", "roles": ["approver", "auditor"]},
    "staff": {"sub": "u-uat-staff", "roles": ["staff"]},
}


def load_env(path=None):
    if not path:
        for cand in (".env.live", ".env"):
            p = os.path.join(ROOT, cand)
            if os.path.exists(p):
                path = p
                break
    env = {}
    if path and os.path.exists(path):
        for line in open(path):
            if "=" in line and not line.startswith("#"):
                k, v = line.rstrip("\n").split("=", 1)
                env[k] = v
    return env


def load_bot_config(path=None, tenant=None, doc_url=None):
    cfg = json.load(open(path or DEFAULT_CFG))
    if tenant:
        cfg["tenant"] = tenant
    if doc_url:
        cfg["documents"] = [{"name": "bot-doc", "url": doc_url, "valid_from": "2026-01-01", "valid_to": "2027-12-31"}]
    return cfg


def creds():
    return json.load(open(os.path.join(STATE, "creds.json")))


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *a, **k):
        return None


_opener = urllib.request.build_opener(_NoRedirect)


def login(user, password):
    verifier = secrets.token_urlsafe(48)
    challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).rstrip(b"=").decode()
    form = urllib.parse.urlencode(dict(redirect_uri=CALLBACK, state="uat", code_challenge=challenge,
                                       code_challenge_method="S256", username=user, password=password)).encode()
    try:
        _opener.open(SSO + "/authorize", form)
        raise RuntimeError("authorize did not redirect for " + user)
    except urllib.error.HTTPError as e:
        if e.code != 302:
            raise RuntimeError("authorize failed %s for %s" % (e.code, user))
        code = urllib.parse.parse_qs(urllib.parse.urlparse(e.headers["Location"]).query)["code"][0]
    body = urllib.parse.urlencode(dict(grant_type="authorization_code", code=code, redirect_uri=CALLBACK,
                                       code_verifier=verifier)).encode()
    return json.load(urllib.request.urlopen(SSO + "/token", body))["access_token"]


def token_for(name):
    return login("%s@%s" % (name, DOMAIN), creds()[name])


def call(tok, method, path, body=None, raw=None, headers=None):
    h = {"Authorization": "Bearer " + tok}
    data = raw
    if body is not None:
        data = json.dumps(body).encode()
        h["Content-Type"] = "application/json"
    h.update(headers or {})
    req = urllib.request.Request(API + path, method=method, data=data, headers=h)
    try:
        r = urllib.request.urlopen(req, timeout=120)
        return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()


def multipart(fields, file_field, filename, content, mime="text/plain"):
    boundary = uuid.uuid4().hex
    parts = []
    for k, v in fields.items():
        if v:
            parts.append(("--%s\r\nContent-Disposition: form-data; name=\"%s\"\r\n\r\n%s\r\n" % (boundary, k, v)).encode())
    parts.append(("--%s\r\nContent-Disposition: form-data; name=\"%s\"; filename=\"%s\"\r\nContent-Type: %s\r\n\r\n"
                  % (boundary, file_field, filename, mime)).encode() + content + b"\r\n")
    parts.append(("--%s--\r\n" % boundary).encode())
    return b"".join(parts), {"Content-Type": "multipart/form-data; boundary=" + boundary}
