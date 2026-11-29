package main

import (
	"os"
	"path/filepath"

	"github.com/mefoxdev/dopler-installer"
)

// Linux: ship the licence and the docs with the programs.
func init() {
	project.OnBuild("linux", func(ctx *dopler.BuildContext) error {
		return copyInto(ctx.Dir, "LICENSE", "README.md")
	})
}

func copyInto(dir string, files ...string) error {
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(f)), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
