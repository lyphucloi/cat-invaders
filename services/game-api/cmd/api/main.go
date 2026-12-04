package main

import (
	"log/slog"
	"os"

	"github.com/lyphucloi/cat-invaders/services/game-api/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		slog.Error("application stopped", "error", err)
		os.Exit(1)
	}
}
