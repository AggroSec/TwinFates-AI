package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DBURL                 string
	JWTSecret             string
	JWTExpiry             time.Duration
	JWTRefreshExpiry      time.Duration
	InternalSecret        string
	OpenRouterAPIKey      string
	OpenRouterModel       string
	OpenRouterCombatModel string
	OpenRouterMaxTokens   int
	Port                  string
	AppEnv                string
	DataDir               string
	WebDir                string
	DebugLogging          bool
	// Whether players see the server's combat log (dice, damage, turns) in
	// each play mode. Strict mode isn't built yet; its setting waits for it.
	CombatLogFreeform bool
	CombatLogStrict   bool
}

// PlayMode is how combat is run: freeform (the AI runs skills) or strict
// (skill buttons the server resolves, not built yet).
type PlayMode string

const (
	PlayFreeform PlayMode = "freeform"
	PlayStrict   PlayMode = "strict"
)

// CombatLogShown says whether log lines are sent to players in a mode.
func (c *Config) CombatLogShown(mode PlayMode) bool {
	if mode == PlayStrict {
		return c.CombatLogStrict
	}
	return c.CombatLogFreeform
}

func LoadConfig() (*Config, error) {
	cfg := &Config{}

	cfg.DBURL = requireEnv("DB_URL")
	cfg.JWTSecret = requireEnv("JWT_SECRET")
	cfg.InternalSecret = requireEnv("INTERNAL_SECRET")
	cfg.OpenRouterAPIKey = requireEnv("OPENROUTER_API_KEY")
	cfg.OpenRouterModel = requireEnv("OPENROUTER_MODEL")
	cfg.OpenRouterCombatModel = requireEnv("OPENROUTER_COMBAT_MODEL")
	cfg.DataDir = requireEnv("DATA_DIR")
	cfg.DebugLogging = parseBool("DEBUG_LOGGING")

	cfg.Port = getEnvOrDefault("PORT", "8080")
	cfg.AppEnv = getEnvOrDefault("APP_ENV", "development")
	cfg.WebDir = getEnvOrDefault("WEB_DIR", "./web/dist")

	var err error
	// development shows the log everywhere; production hides it in freeform
	cfg.CombatLogFreeform, err = parseBoolOr("COMBAT_LOG_FREEFORM", cfg.AppEnv == "development")
	if err != nil {
		return nil, err
	}
	cfg.CombatLogStrict, err = parseBoolOr("COMBAT_LOG_STRICT", true)
	if err != nil {
		return nil, err
	}

	cfg.JWTExpiry, err = parseDuration("JWT_EXPIRY", "15m")
	if err != nil {
		return nil, err
	}
	cfg.JWTRefreshExpiry, err = parseDuration("JWT_REFRESH_EXPIRY", "168h")
	if err != nil {
		return nil, err
	}
	cfg.OpenRouterMaxTokens, err = parseInt("OPENROUTER_MAX_TOKENS", "2048")
	if err != nil {
		return nil, err
	}

	return cfg, nil

}

func parseBool(key string) bool {
	val := os.Getenv(key)
	if val == "" {
		panic(fmt.Sprintf("boolean not set correctly for %s", key))
	}
	var result bool
	if strings.ToLower(val) == "true" {
		result = true
	} else if strings.ToLower(val) == "false" {
		result = false
	} else {
		panic(fmt.Sprintf("boolean not set correctly for %s", key))
	}
	return result
}

// parseBoolOr reads an optional true/false setting, using def when it's unset.
func parseBoolOr(key string, def bool) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "":
		return def, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be true or false, got %q", key, os.Getenv(key))
	}
}

func requireEnv(key string) string {
	val := os.Getenv(key)
	if val == "" {
		panic(fmt.Sprintf("required env var %s is not set", key))
	}
	return val
}

func getEnvOrDefault(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func parseDuration(key, defaultVal string) (time.Duration, error) {
	val := getEnvOrDefault(key, defaultVal)
	d, err := time.ParseDuration(val)
	if err != nil {
		return 0, fmt.Errorf("invalid duration for %s: %w", key, err)
	}
	return d, nil
}

func parseInt(key, defaultVal string) (int, error) {
	val := getEnvOrDefault(key, defaultVal)
	n, err := strconv.Atoi(val)
	if err != nil {
		return 0, fmt.Errorf("invalid int for %s: %w", key, err)
	}
	return n, nil
}
