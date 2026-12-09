package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	SafeModeOff      = "off"
	SafeModeFlag     = "flag"
	SafeModeSanitize = "sanitize"

	CacheModePrefixLock = "prefix_lock"
	CacheModeWindowed   = "windowed"

	DefaultMaxBodyBytes  int64 = 32 * 1024 * 1024
	DefaultStepCacheSize       = 4096
)

// SafetyConfig controls HTML/text/JSON visibility filtering and injection scanning.
type SafetyConfig struct {
	Mode           string
	UntrustedLabel bool
	DropAriaHidden bool
	KeepAttrs      map[string]bool
}

// Config is the centralized runtime configuration loaded from environment variables.
type Config struct {
	ProxyPort    string
	ControlPort  string
	ProxyBindIP  string
	UpstreamURL  string
	GatewayKey   string
	ForceAuthKey bool
	UIOrigin     string
	DBPath       string

	ShadowMode   bool
	CanaryPct    int
	MaxBodyBytes int64

	CacheMode  string
	KeepRecent int
	Safety     SafetyConfig

	FoldEnabled   bool
	FoldEndpoint  string
	FoldModel     string
	FoldMinBytes  int
	FoldChunkSize int
	FoldTimeout   time.Duration

	StepCacheEnabled bool
	StepCacheSize    int
}

// Load reads all Stenix environment variables once into a validated Config struct.
func Load() Config {
	safeMode := strings.ToLower(strings.TrimSpace(EnvStr("STENIX_SAFE", SafeModeFlag)))
	switch safeMode {
	case SafeModeOff, SafeModeFlag, SafeModeSanitize:
	default:
		safeMode = SafeModeFlag
	}

	var keepAttrs map[string]bool
	if raw := strings.TrimSpace(os.Getenv("STENIX_KEEP_ATTRS")); raw != "" {
		keepAttrs = make(map[string]bool)
		for _, part := range strings.Split(raw, ",") {
			if attr := strings.ToLower(strings.TrimSpace(part)); attr != "" {
				keepAttrs[attr] = true
			}
		}
	}

	cacheMode := strings.ToLower(strings.TrimSpace(EnvStr("STENIX_CACHE_MODE", CacheModePrefixLock)))
	if cacheMode != CacheModeWindowed {
		cacheMode = CacheModePrefixLock
	}

	canaryPct := EnvInt("STENIX_CANARY_PCT", 0, 0)
	if canaryPct > 100 {
		canaryPct = 100
	}

	maxBody := DefaultMaxBodyBytes
	if v := os.Getenv("MAX_BODY_BYTES"); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			maxBody = parsed
		}
	}

	return Config{
		ProxyPort:    EnvStr("PORT", "8080"),
		ControlPort:  EnvStr("CONTROL_PORT", "9090"),
		ProxyBindIP:  EnvStr("PROXY_BIND_IP", "127.0.0.1"),
		UpstreamURL:  EnvStr("UPSTREAM_URL", "https://openrouter.ai/api"),
		GatewayKey:   strings.TrimSpace(os.Getenv("STENIX_GATEWAY_KEY")),
		ForceAuthKey: EnvBool("FORCE_UPSTREAM_KEY", false),
		UIOrigin:     EnvStr("STENIX_UI_ORIGIN", "http://localhost:3000"),
		DBPath:       EnvStr("STENIX_DB", "./stenix.db"),

		ShadowMode:   !strings.EqualFold(EnvStr("STENIX_MODE", "shadow"), "active"),
		CanaryPct:    canaryPct,
		MaxBodyBytes: maxBody,

		CacheMode:  cacheMode,
		KeepRecent: EnvInt("STENIX_KEEP_RECENT", 3, 1),
		Safety: SafetyConfig{
			Mode:           safeMode,
			UntrustedLabel: EnvBool("STENIX_UNTRUSTED_LABEL", false),
			DropAriaHidden: EnvBool("STENIX_DROP_ARIA_HIDDEN", false),
			KeepAttrs:      keepAttrs,
		},

		FoldEnabled:   EnvBool("STENIX_FOLD", false),
		FoldEndpoint:  EnvStr("FOLD_ENDPOINT", "http://127.0.0.1:9931/v1/chat/completions"),
		FoldModel:     EnvStr("FOLD_MODEL", "local-folder"),
		FoldMinBytes:  EnvInt("FOLD_MIN_BYTES", 3000, 256),
		FoldChunkSize: EnvInt("FOLD_CHUNK_SIZE", 6, 2),
		FoldTimeout:   time.Duration(EnvInt("FOLD_TIMEOUT_MS", 1500, 1)) * time.Millisecond,

		StepCacheEnabled: EnvBool("STENIX_STEP_CACHE", true),
		StepCacheSize:    EnvInt("STEP_CACHE_SIZE", DefaultStepCacheSize, 64),
	}
}

func EnvStr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func EnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	return strings.EqualFold(v, "true")
}

func EnvInt(key string, fallback, minVal int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed >= minVal {
			return parsed
		}
	}
	return fallback
}
