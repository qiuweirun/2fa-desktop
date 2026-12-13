package main

import (
	"embed"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/qiuweirun/2fa-desktop/internal/core"
)

// Wails embeds the built frontend into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	redirectLogs()

	ctx := setup()

	if err := ctx.app.Run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

// redirectLogs sends the standard logger to a file.
//
// The application is built as a Windows GUI program, so it has no console.
// Without this, every log line would try to write to a console that does
// not exist, and the frameworks in use print a few lines on startup.
func redirectLogs() {
	dir, err := core.DefaultDataDir()
	if err != nil {
		// Without a data directory there is nowhere to write the log, so
		// the messages are dropped rather than crashing the application.
		log.SetOutput(io.Discard)
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.SetOutput(io.Discard)
		return
	}
	file, err := os.OpenFile(filepath.Join(dir, "2fa-desktop.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		log.SetOutput(io.Discard)
		return
	}
	log.SetOutput(file)
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("2fa-desktop: ")
}
