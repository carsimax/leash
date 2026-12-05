// Package doctor holds the vocabulary of health checks and a runner that
// executes caller-supplied checks in order. It never executes a remedy.
package doctor

import "context"

// CheckID names a health check.
type CheckID string

const (
	CheckStateJSON             CheckID = "state:json"
	CheckInstalledAssetVersion CheckID = "installed:asset_version"
	CheckEngramReachable       CheckID = "engram:reachable"
	CheckDiskSpace             CheckID = "disk:space"
)

// ToolCheckID returns the ID of the check for a tool binary.
func ToolCheckID(tool string) CheckID {
	return CheckID("tool:" + tool)
}

// Status is the outcome of a health check.
type Status string

const (
	StatusPass Status = "pass"
	StatusWarn Status = "warn"
	StatusFail Status = "fail"
)

// RemedyID names a known way to fix a failed check.
type RemedyID string

const (
	RemedyInstallTool        RemedyID = "install-tool"
	RemedyRemoveDuplicates   RemedyID = "remove-duplicate-tools"
	RemedyInstall            RemedyID = "install"
	RemedyRepairState        RemedyID = "repair-state"
	RemedyInspectStateAccess RemedyID = "inspect-state-access"
	RemedySync               RemedyID = "sync"
	RemedyStartEngram        RemedyID = "start-engram"
	RemedyInspectEngram      RemedyID = "inspect-engram"
	RemedyFreeDiskSpace      RemedyID = "free-disk-space"
)

// RemedyCategory groups remedies by what they touch.
type RemedyCategory string

const (
	RemedyCategoryInstall       RemedyCategory = "install"
	RemedyCategoryConfiguration RemedyCategory = "configuration"
	RemedyCategoryEnvironment   RemedyCategory = "environment"
	RemedyCategoryService       RemedyCategory = "service"
	RemedyCategoryStorage       RemedyCategory = "storage"
)

// ActionMode says how much user involvement a remedy needs.
type ActionMode string

const (
	ActionAutomatic    ActionMode = "automatic"
	ActionConfirmation ActionMode = "confirmation"
	ActionManualOnly   ActionMode = "manual-only"
)

// Platform names an operating environment a remedy applies to.
type Platform string

const (
	PlatformWindows Platform = "windows"
	PlatformMacOS   Platform = "macos"
	PlatformLinux   Platform = "linux"
	PlatformWSL     Platform = "wsl"
)

// Remedy describes a fix; it is a description only.
type Remedy struct {
	ID                 RemedyID
	Description        string
	Category           RemedyCategory
	ActionMode         ActionMode
	Eligible           bool
	EligibilityReason  string
	SupportedPlatforms []Platform
}

// remedyClass is the classification of one allowlisted remedy.
type remedyClass struct {
	category RemedyCategory
	mode     ActionMode
	eligible bool
	reason   string
}

// unlistedRemedy classifies every ID that has no row in remedyClasses.
var unlistedRemedy = remedyClass{mode: ActionManualOnly, reason: "remedy is not allowlisted"}

// remedyClasses is the allowlist: adding a remedy is one row.
var remedyClasses = map[RemedyID]remedyClass{
	RemedyInstallTool:        {RemedyCategoryInstall, ActionManualOnly, false, "no bounded managed install was identified"},
	RemedyInstall:            {RemedyCategoryInstall, ActionManualOnly, false, "no bounded managed install was identified"},
	RemedyRemoveDuplicates:   {RemedyCategoryEnvironment, ActionManualOnly, false, "binary ownership is unknown"},
	RemedyRepairState:        {RemedyCategoryConfiguration, ActionManualOnly, false, "no safe recovery source was identified"},
	RemedyInspectStateAccess: {RemedyCategoryConfiguration, ActionManualOnly, false, "file access and ownership require manual inspection"},
	RemedySync:               {RemedyCategoryConfiguration, ActionConfirmation, true, "requires managed state and existing sync safeguards"},
	RemedyStartEngram:        {RemedyCategoryService, ActionManualOnly, false, "external process and log ownership is unknown"},
	RemedyInspectEngram:      {RemedyCategoryService, ActionManualOnly, false, "external process and log ownership is unknown"},
	RemedyFreeDiskSpace:      {RemedyCategoryStorage, ActionManualOnly, false, "disk cleanup is user-owned"},
}

// NewRemedy returns a remedy classified by its ID. The platform slice is
// allocated per remedy so that a caller's write cannot reach another remedy.
func NewRemedy(id RemedyID, description string) *Remedy {
	class, ok := remedyClasses[id]
	if !ok {
		class = unlistedRemedy
	}
	return &Remedy{
		ID:                 id,
		Description:        description,
		Category:           class.category,
		ActionMode:         class.mode,
		Eligible:           class.eligible,
		EligibilityReason:  class.reason,
		SupportedPlatforms: []Platform{PlatformWindows, PlatformMacOS, PlatformLinux, PlatformWSL},
	}
}

// Result is the outcome of one check.
type Result struct {
	Name   CheckID
	Status Status
	Detail string
	Remedy *Remedy
}

// Report is the ordered outcome of a run.
type Report struct {
	Checks []Result
}

// Check is one health check.
type Check struct {
	ID  CheckID
	Run func(context.Context) Result
}

// Runner executes checks in declaration order.
type Runner struct {
	Checks []Check
}

// Run calls every check once, in order, with ctx unchanged. A check that
// panics or has no Run function is reported as failed and does not stop the
// others. Each result is named after its check.
func (r Runner) Run(ctx context.Context) Report {
	report := Report{Checks: make([]Result, len(r.Checks))}
	for i, check := range r.Checks {
		report.Checks[i] = runCheck(ctx, check)
	}
	return report
}

func runCheck(ctx context.Context, check Check) (result Result) {
	defer func() {
		// The panic value stays out of the user-visible report. A nil Run
		// panics on the call and ends up here too.
		if recover() != nil {
			result = Result{Status: StatusFail, Detail: "check failed unexpectedly"}
		}
		result.Name = check.ID
	}()
	return check.Run(ctx)
}
