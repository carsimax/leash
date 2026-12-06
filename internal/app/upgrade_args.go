package app

import (
	"errors"
	"fmt"
	"strings"
)

// errUnsupportedUpgradeArgument is wrapped by every rejected upgrade option.
var errUnsupportedUpgradeArgument = errors.New("unsupported upgrade argument")

// upgradeArgs is the parsed form of the arguments after "upgrade".
type upgradeArgs struct {
	dryRun     bool
	noBackup   bool
	toolFilter []string
}

// parseUpgradeArgs reads options and tool filters in one pass. After a bare
// "--" every argument is a tool filter.
func parseUpgradeArgs(args []string) (upgradeArgs, error) {
	var parsed upgradeArgs
	optionsEnded := false
	for _, arg := range args {
		switch {
		case optionsEnded:
			parsed.toolFilter = append(parsed.toolFilter, arg)
		case arg == "--":
			optionsEnded = true
		case arg == "--dry-run" || arg == "-n":
			parsed.dryRun = true
		case arg == "--no-backup":
			parsed.noBackup = true
		case strings.HasPrefix(arg, "-"):
			return upgradeArgs{}, fmt.Errorf("%w: %q", errUnsupportedUpgradeArgument, arg)
		default:
			parsed.toolFilter = append(parsed.toolFilter, arg)
		}
	}
	return parsed, nil
}
