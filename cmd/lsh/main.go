// Command lsh is the process entry point: it fixes the reported version,
// runs the application and maps a returned error to exit status 1.
package main

import (
	"fmt"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/app"
)

// version is replaceable at build time with -ldflags "-X main.version=<value>".
var version = app.DefaultVersion

func main() {
	app.Version = app.ResolveVersion(version)
	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
