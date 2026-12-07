package main

import (
	"fmt"
	"sort"
	"strings"
)

// Axis is an opt-in population of journeys that runs only when --axis names
// it. Each axis says how it differs from the black-box core (Properties) and
// which review stance its journeys take.
type Axis struct {
	Name       string
	Title      string
	BlackBox   bool
	Properties []string
	Review     ReviewPrecondition
	Journeys   func() []Journey
}

// registeredAxes holds every axis in the order its file registered it.
var registeredAxes []Axis

// RegisterAxis adds an axis to the registry. Axis files call it from init().
// The axis's journey constructor is wrapped so that whatever it returns
// carries the axis's own review mode.
func RegisterAxis(axis Axis) {
	if build := axis.Journeys; build != nil {
		review := axis.Review
		axis.Journeys = func() []Journey {
			return declareAxisJourneyReviewMode(build(), review)
		}
	}
	registeredAxes = append(registeredAxes, axis)
}

// Axes returns a copy of the registry ordered by name.
func Axes() []Axis {
	sorted := make([]Axis, len(registeredAxes))
	copy(sorted, registeredAxes)
	sort.Slice(sorted, func(a, b int) bool { return sorted[a].Name < sorted[b].Name })
	return sorted
}

// axisNames lists the registered axis names in Axes() order.
func axisNames() []string {
	axes := Axes()
	names := make([]string, 0, len(axes))
	for _, axis := range axes {
		names = append(names, axis.Name)
	}
	return names
}

// selectAxes resolves the --axis value. An empty selection is the default
// core-only run; a lone "all" picks every registered axis; any other part
// must name an axis exactly.
func selectAxes(value string) ([]Axis, error) {
	var wanted []string
	for _, part := range strings.Split(value, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			wanted = append(wanted, trimmed)
		}
	}
	if len(wanted) == 0 {
		return nil, nil
	}
	available := Axes()
	if len(wanted) == 1 && wanted[0] == "all" {
		return available, nil
	}
	var selected []Axis
	for _, name := range wanted {
		axis, ok := b3FindAxis(available, name)
		if !ok {
			return nil, b3UnknownAxisError(name)
		}
		selected = append(selected, axis)
	}
	return selected, nil
}

func b3FindAxis(axes []Axis, name string) (Axis, bool) {
	for _, axis := range axes {
		if axis.Name == name {
			return axis, true
		}
	}
	return Axis{}, false
}

func b3UnknownAxisError(name string) error {
	names := axisNames()
	if len(names) == 0 {
		return fmt.Errorf("unknown axis %q (none are registered in this build, or `all`)", name)
	}
	return fmt.Errorf("unknown axis %q (registered: %s, or `all`)", name, strings.Join(names, ", "))
}

// validateAxes checks each axis declaration and that no journey ID is shared
// with the core corpus or with another axis.
func validateAxes(axes []Axis, core []Journey) error {
	owners := map[string]string{}
	for _, journey := range core {
		owners[journey.ID] = "the core corpus"
	}
	var problems []string
	report := func(name, format string, args ...any) {
		problems = append(problems, name+": "+fmt.Sprintf(format, args...))
	}
	for _, axis := range axes {
		if strings.TrimSpace(axis.Title) == "" {
			report(axis.Name, "declares no title")
		}
		if len(axis.Properties) == 0 {
			report(axis.Name, "declares no properties; an axis exists because it differs from the black-box core, and one that will not say how differs silently")
		}
		if axis.Review != reviewOptedIn && axis.Review != reviewUntouched {
			report(axis.Name, "declares no review mode; set Review to reviewOptedIn or reviewUntouched")
		}
		if axis.Journeys == nil {
			report(axis.Name, "contributes no journeys")
			continue
		}
		for _, journey := range axis.Journeys() {
			if owner, taken := owners[journey.ID]; taken {
				report(axis.Name, "journey id %s is already used by %s", journey.ID, owner)
				continue
			}
			owners[journey.ID] = "axis " + axis.Name
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("axis declaration errors:\n  %s", strings.Join(problems, "\n  "))
}

// AxisRecord is the provenance of one selected axis in results axes[].
type AxisRecord struct {
	Name       string   `json:"name"`
	Title      string   `json:"title"`
	BlackBox   bool     `json:"black_box"`
	Properties []string `json:"properties"`
	JourneyIDs []string `json:"journey_ids"`
}

// axisRecord describes an axis and the journeys it contributed to a run.
func axisRecord(axis Axis, journeys []Journey) AxisRecord {
	record := AxisRecord{
		Name:       axis.Name,
		Title:      axis.Title,
		BlackBox:   axis.BlackBox,
		Properties: axis.Properties,
	}
	for _, journey := range journeys {
		record.JourneyIDs = append(record.JourneyIDs, journey.ID)
	}
	return record
}
