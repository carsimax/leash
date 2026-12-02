package model

// DefaultComponents returns the managed components every install selects
// unless --component overrides them.
func DefaultComponents() []ComponentID {
	return []ComponentID{
		ComponentEngram,
		ComponentSkills,
		ComponentContext7,
		ComponentPermission,
		ComponentGGA,
		ComponentPersona,
	}
}
