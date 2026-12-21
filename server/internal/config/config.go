package config

import "os"

// Config contains settings required to start the HTTP server.
// Secrets and external service settings will be added by the owning modules.
type Config struct {
	HTTPAddr string
}

func Load() Config {
	addr := os.Getenv("SERVER_HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	return Config{HTTPAddr: addr}
}
