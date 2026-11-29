// Command build packages ViDe2D with Dopler (github.com/mefoxdev/dopler-installer).
//
//	go run ./cmd/build                          # .dop for every target
//	go run ./cmd/build -format appimage,dop -installer
//	go run ./cmd/build -t linux/amd64 -format appimage
//
// Output goes to out/. Version comes from `git describe` (override with
// VERSION=1.2.3), like build/*.sh. Per-OS steps live in linux.go / windows.go.
// Use `go run ./cmd/build` (not `.../main.go`) so those files are included.
package main

import (
	"os"
	"os/exec"
	"strings"

	"github.com/mefoxdev/dopler-installer"
)

// programs of ViDe2D; the first is the main executable of the package.
var programs = []struct {
	name string
	gui  bool // windowed program: no console on Windows
}{
	{"vide-studio", true},
	{"vide-client", true},
	{"vide-run", false}, // keeps the console for script print output
}

var project = newProject()

func newProject() *dopler.Project {
	version := os.Getenv("VERSION")
	if version == "" {
		if out, err := exec.Command("git", "describe", "--tags", "--always", "--dirty").Output(); err == nil {
			version = strings.TrimSpace(string(out))
		}
	}
	if version == "" {
		version = "dev"
	}
	p := dopler.NewProject("vide2d", version)
	m := p.Manifest
	m.Title = "ViDe2D"
	m.Publisher = "ViDe2D"
	m.License = "see LICENSE"
	m.Exec = "vide-studio"
	m.Targets = map[string]dopler.Target{
		"linux/amd64":   {},
		"linux/arm64":   {},
		"windows/amd64": {},
		"windows/arm64": {},
	}
	p.Ldflags = "-s -w -X main.version=" + version
	p.GoFlags = []string{"-buildvcs=false"}
	// All programs are built by the hooks below, into one package.
	p.OnBuild("", func(ctx *dopler.BuildContext) error {
		for _, pr := range programs {
			ld := ""
			if ctx.GOOS == "windows" && pr.gui {
				ld = "-H=windowsgui"
			}
			if err := ctx.GoBuild("./cmd/"+pr.name, pr.name, ld); err != nil {
				return err
			}
		}
		return nil
	})
	return p
}

func main() { dopler.Main(project) }
