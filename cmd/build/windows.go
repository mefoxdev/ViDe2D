package main

import "github.com/mefoxdev/dopler-installer"

// Windows: same extras as on Linux.
func init() {
	project.OnBuild("windows", func(ctx *dopler.BuildContext) error {
		return copyInto(ctx.Dir, "LICENSE", "README.md")
	})
}
