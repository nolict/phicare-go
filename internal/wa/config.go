package wa

import "os"

// Defaults mirror ../phicare/core/config.ts.
const (
	DefaultRegistrationEndpoint = "https://v.whatsapp.net/v2/code"
	DefaultWAVersion            = "2.26.47.73"
	DefaultWATokenSalt          = "0a1mLfGUIBVrMKF1RdvLI5lkRBvof6vn0fD2QRSM"
)

var (
	IOSVersions  = []string{"17.5.1", "17.6.1", "18.0", "18.1.1", "16.7.8"}
	DeviceModels = []string{
		"Apple-iPhone_13",
		"Apple-iPhone_13_Pro",
		"Apple-iPhone_14",
		"Apple-iPhone_14_Pro",
		"Apple-iPhone_15",
		"Apple-iPhone_15_Pro",
		"Apple-iPhone_12",
		"Apple-iPhone_SE_3",
	}
)

// Config is resolved once at process start; tests can override fields.
type Config struct {
	Endpoint    string
	WAVersion   string
	TokenSalt   string
	TimeoutSecs int
	Debug       bool
}

func DefaultConfig() Config {
	cfg := Config{
		Endpoint:    DefaultRegistrationEndpoint,
		WAVersion:   DefaultWAVersion,
		TokenSalt:   DefaultWATokenSalt,
		TimeoutSecs: 15,
		Debug:       os.Getenv("WA_DEBUG") != "",
	}
	if v := os.Getenv("WA_ENDPOINT"); v != "" {
		cfg.Endpoint = v
	}
	if v := os.Getenv("WA_VERSION"); v != "" {
		cfg.WAVersion = v
	}
	if v := os.Getenv("WA_TOKEN_SALT"); v != "" {
		cfg.TokenSalt = v
	}
	return cfg
}
