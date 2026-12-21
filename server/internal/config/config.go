package config

import (
	"os"
	"strconv"
)

// Config contains settings required to start the HTTP server.
// Secrets and external service settings will be added by the owning modules.
type Config struct {
	HTTPAddr       string
	DevAuthEnabled bool
}

func Load() Config {
	addr := os.Getenv("SERVER_HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	devAuthEnabled, _ := strconv.ParseBool(os.Getenv("SERVER_DEV_AUTH_ENABLED"))

	return Config{
		HTTPAddr:       addr,
		DevAuthEnabled: devAuthEnabled,
	}
}
