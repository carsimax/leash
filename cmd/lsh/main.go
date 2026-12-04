package main

import (
	"fmt"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/app"
)

// version defaults to the leash release version so a plain go install reports
// it; an ldflags -X override at build time can still replace it.
var version = app.DefaultVersion

func main() {
	app.Version = app.ResolveVersion(version)

	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
