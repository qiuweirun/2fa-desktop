package main

import (
	"embed"
	"log"
)

// Wails embeds the built frontend into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	ctx := setup()

	if err := ctx.app.Run(); err != nil {
		log.Fatal(err)
	}
}
