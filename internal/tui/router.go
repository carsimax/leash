package tui

// Route is the static forward and backward neighbour of a screen.
// ScreenUnknown marks a direction that has no neighbour.
type Route struct {
	Forward  Screen
	Backward Screen
}

// linearRoutes is the route table. Screens without an entry have no route.
var linearRoutes = map[Screen]Route{
	ScreenWelcome:           {Forward: ScreenDetection},
	ScreenDetection:         {Forward: ScreenDependencyTree, Backward: ScreenWelcome},
	ScreenClaudeModelPicker: {Forward: ScreenDependencyTree, Backward: ScreenDetection},
	ScreenDependencyTree:    {Forward: ScreenReview, Backward: ScreenDetection},
	ScreenReview:            {Forward: ScreenInstalling, Backward: ScreenDependencyTree},
	ScreenInstalling:        {Forward: ScreenComplete, Backward: ScreenReview},
	ScreenComplete:          {Backward: ScreenInstalling},

	ScreenBackups:        {Backward: ScreenWelcome},
	ScreenRestoreConfirm: {Backward: ScreenBackups},
	ScreenRestoreResult:  {Backward: ScreenBackups},
	ScreenDeleteConfirm:  {Backward: ScreenBackups},
	ScreenDeleteResult:   {Backward: ScreenBackups},
	ScreenRenameBackup:   {Backward: ScreenBackups},

	ScreenReviewStoreResetConfirm: {Backward: ScreenWelcome},
	ScreenReviewStoreResetResult:  {Backward: ScreenWelcome},
	ScreenReviewMode:              {Backward: ScreenWelcome},

	ScreenUpgrade:     {Backward: ScreenWelcome},
	ScreenSync:        {Backward: ScreenWelcome},
	ScreenUpgradeSync: {Backward: ScreenWelcome},

	ScreenUninstallMode:        {Backward: ScreenWelcome},
	ScreenUninstall:            {Backward: ScreenUninstallMode},
	ScreenUninstallComponents:  {Backward: ScreenUninstall},
	ScreenUninstallEngramScope: {Backward: ScreenUninstallComponents},
	ScreenUninstallResult:      {Backward: ScreenWelcome},

	ScreenUpdatePrompt: {Backward: ScreenWelcome},
}

// NextScreen returns the forward neighbour of screen.
func NextScreen(screen Screen) (Screen, bool) {
	route, ok := linearRoutes[screen]
	if !ok || route.Forward == ScreenUnknown {
		return ScreenUnknown, false
	}
	return route.Forward, true
}

// PreviousScreen returns the backward neighbour of screen.
func PreviousScreen(screen Screen) (Screen, bool) {
	route, ok := linearRoutes[screen]
	if !ok || route.Backward == ScreenUnknown {
		return ScreenUnknown, false
	}
	return route.Backward, true
}
