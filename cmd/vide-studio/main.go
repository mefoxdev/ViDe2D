// Command vide-studio launches the ViDe-studio editor.
package main

import (
	"log"
	"os"
	"runtime/debug"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vide2d/vide-studio/internal/studio"
)

// usage: vide-studio [project.vide.json]
func main() {
	// A soft limit: the collector works harder near it instead of growing the
	// heap until the system kills the process.
	debug.SetMemoryLimit(1536 << 20)
	path := "project.vide.json"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	ebiten.SetWindowTitle("ViDe-studio")
	ebiten.SetWindowSize(1280, 760)
	ebiten.SetWindowSizeLimits(1100, 560, -1, -1)
	ebiten.SetWindowClosingHandled(true) // the studio asks before discarding unsaved changes
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(studio.New(path)); err != nil {
		log.Fatal(err)
	}
}
