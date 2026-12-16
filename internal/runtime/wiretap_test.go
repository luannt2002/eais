package runtime

import "testing"

func TestDevWireTapDoubleKeyFailClosedGate(t *testing.T) {
	t.Cleanup(func() {
		t.Setenv("EAIS_ENV", "")
		t.Setenv("EAIS_DEV_WIRETAP", "")
		ConfigureDevWireTap()
	})

	cases := []struct {
		name string
		env  string
		flag string
		want bool
	}{
		{"empty_env_and_flag", "", "", false},
		{"prod_with_flag_true_must_fail_closed", "prod", "true", false},
		{"production_with_flag_1_must_fail_closed", "production", "1", false},
		{"staging_with_flag_true_must_fail_closed", "staging", "true", false},
		{"dev_without_flag_disabled_by_default", "dev", "", false},
		{"dev_with_flag_false", "dev", "false", false},
		{"dev_with_flag_true_enabled", "dev", "true", true},
		{"local_with_flag_1_enabled", "local", "1", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("EAIS_ENV", tc.env)
			t.Setenv("EAIS_DEV_WIRETAP", tc.flag)
			if got := ConfigureDevWireTap(); got != tc.want {
				t.Fatalf("ConfigureDevWireTap(env=%q, flag=%q) = %v, want %v", tc.env, tc.flag, got, tc.want)
			}
		})
	}
}
