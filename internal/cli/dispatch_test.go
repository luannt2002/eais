package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunValidAndInvalidCommands(t *testing.T) {
	t.Setenv("EAIS_PG_DSN", "")
	t.Setenv("EAIS_PG_ADMIN_DSN", "")
	for _, c := range []struct {
		args []string
		code int
		msg  string
	}{
		{nil, 2, "ứng dụng EAIS"},
		{[]string{"lenh-la"}, 2, "lệnh lạ"},
		{[]string{"help"}, 0, ""},
		{[]string{"serve"}, 2, "EAIS_SSO_JWKS_URL"},
		{[]string{"serve", "-pack", "p"}, 2, "flag provided but not defined: -pack"},
		{[]string{"sync-pack"}, 2, "cần -pack"},
		{[]string{"ingest"}, 2, "cần -pack và -data"},
		{[]string{"migrate"}, 2, "EAIS_PG_ADMIN_DSN"},
		{[]string{"trace"}, 2, "cần -tenant"},
		{[]string{"trace", "-tenant", "t"}, 2, "đúng 1 đối số"},
		{[]string{"trace", "diff", "-tenant", "t", "a"}, 2, "đúng 2 đối số"},
		{[]string{"trace", "-tenant", "../x", "id"}, 2, "không hợp lệ"},
		{[]string{"quarantine", "-tenant", "t"}, 2, "đúng 1 đối số"},
		{[]string{"trace", "-tenant", "t", "id"}, 2, "EAIS_PG_DSN"},
	} {
		var out, errb bytes.Buffer
		code := Run(c.args, &out, &errb)
		if code != c.code || !strings.Contains(out.String()+errb.String(), c.msg) {
			t.Errorf("Run(%v) = %d, muốn %d có %q:\n%s%s", c.args, code, c.code, c.msg, out.String(), errb.String())
		}
	}
}
