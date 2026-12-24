package main

import (
	"log/slog"
	"os"

	"github.com/EthanShen10086/earnings-sync/internal/app"
	"github.com/EthanShen10086/earnings-sync/internal/observe"
	"github.com/EthanShen10086/earnings-sync/internal/redact"
)

func main() {
	observe.InstallDefaultLogger()
	if err := app.Run(); err != nil {
		slog.Error("earnings-sync exit", "err", redact.String(err.Error()))
		os.Exit(1)
	}
}
