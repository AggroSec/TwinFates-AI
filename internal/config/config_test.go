package config

import "testing"

func setRequired(t *testing.T) {
	for _, k := range []string{"DB_URL", "JWT_SECRET", "INTERNAL_SECRET", "OPENROUTER_API_KEY", "OPENROUTER_MODEL", "OPENROUTER_COMBAT_MODEL", "DATA_DIR"} {
		t.Setenv(k, "x")
	}
	t.Setenv("DEBUG_LOGGING", "false")
}

func TestCombatLogDefaults(t *testing.T) {
	cases := []struct {
		name                 string
		appEnv, free, strict string
		wantFree, wantStrict bool
	}{
		{"development shows everything", "development", "", "", true, true},
		{"production hides freeform", "production", "", "", false, true},
		{"env var wins in production", "production", "true", "false", true, false},
		{"env var wins in development", "development", "false", "", false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("APP_ENV", c.appEnv)
			t.Setenv("COMBAT_LOG_FREEFORM", c.free)
			t.Setenv("COMBAT_LOG_STRICT", c.strict)
			cfg, err := LoadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.CombatLogFreeform != c.wantFree || cfg.CombatLogStrict != c.wantStrict {
				t.Errorf("freeform=%v strict=%v, want %v %v", cfg.CombatLogFreeform, cfg.CombatLogStrict, c.wantFree, c.wantStrict)
			}
			if cfg.CombatLogShown(PlayFreeform) != c.wantFree || cfg.CombatLogShown(PlayStrict) != c.wantStrict {
				t.Error("CombatLogShown doesn't match the settings")
			}
		})
	}
}

func TestCombatLogBadValue(t *testing.T) {
	setRequired(t)
	t.Setenv("COMBAT_LOG_FREEFORM", "yes")
	if _, err := LoadConfig(); err == nil {
		t.Error("a value other than true/false should be an error")
	}
}
