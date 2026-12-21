package middleware

import "testing"

func TestQAControlsEnabledOnlyOutsideProd(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		name string
		vars map[string]string
		want bool
	}{
		{"mặc định tắt", map[string]string{}, false},
		{"bật ở dev", map[string]string{"EAIS_QA_CONTROLS": "true", "EAIS_ENV": "dev"}, true},
		{"bật ở uat", map[string]string{"EAIS_QA_CONTROLS": "1", "EAIS_ENV": "uat"}, true},
		{"prod luôn tắt dù cờ bật", map[string]string{"EAIS_QA_CONTROLS": "true", "EAIS_ENV": "prod"}, false},
		{"production luôn tắt", map[string]string{"EAIS_QA_CONTROLS": "true", "EAIS_ENV": "production"}, false},
		{"cờ sai giá trị", map[string]string{"EAIS_QA_CONTROLS": "yes", "EAIS_ENV": "dev"}, false},
	}
	for _, c := range cases {
		if got := QAControlsEnabled(env(c.vars)); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
