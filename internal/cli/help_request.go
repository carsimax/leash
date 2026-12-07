package cli

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

// helpRequestError reports an explicit -h/--help. Its text is the usage of the
// flag set, which the command prints before succeeding.
type helpRequestError struct {
	usage string
}

func (e *helpRequestError) Error() string {
	return e.usage
}

// parseCommandFlags parses args with fs, capturing what the flag package would
// print. A help request becomes a *helpRequestError; any other parse error is
// extended with the usage text and the help command of the flag set.
func parseCommandFlags(fs *flag.FlagSet, args []string) error {
	var captured bytes.Buffer
	previous := fs.Output()
	fs.SetOutput(&captured)
	defer fs.SetOutput(previous)

	err := fs.Parse(args)
	if err == nil {
		return nil
	}
	usage := capturedUsage(captured.String())
	if errors.Is(err, flag.ErrHelp) {
		return &helpRequestError{usage: usage}
	}
	if usage == "" {
		return err
	}
	return fmt.Errorf("%w — run `lsh %s --help` for the supported flags:\n%s", err, fs.Name(), usage)
}

// capturedUsage keeps the captured output from the first "Usage of " onward,
// which drops the error line the flag package prints above the usage.
func capturedUsage(output string) string {
	start := strings.Index(output, "Usage of ")
	if start < 0 {
		return ""
	}
	return strings.TrimRight(output[start:], "\n")
}

// writeHelpRequest prints the usage of a help request and reports success; any
// other value, nil included, is returned unchanged without printing.
func writeHelpRequest(err error, stdout io.Writer) error {
	var help *helpRequestError
	if !errors.As(err, &help) {
		return err
	}
	_, _ = fmt.Fprintln(stdout, help.usage)
	return nil
}
