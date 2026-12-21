package main

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/shensiying/hok_viking_bot/server/internal/app"
	"github.com/shensiying/hok_viking_bot/server/internal/config"
	"github.com/shensiying/hok_viking_bot/server/internal/httpapi"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	registry := app.NewRegistry(app.ExampleModule{})
	handler := httpapi.NewHandler(logger, registry)
	handler = httpapi.WithDevUser(cfg.DevAuthEnabled, handler)

	logger.Info("starting server", "addr", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, handler); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
