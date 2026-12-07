package reviewtransaction

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// StatusPhase names one measured phase of `review status`.
type StatusPhase string

const (
	StatusPhaseRepositoryIdentityResolution   StatusPhase = "repository_identity_resolution"
	StatusPhaseSnapshotConstruction           StatusPhase = "snapshot_construction"
	StatusPhaseImplicitBaseRangeDerivation    StatusPhase = "implicit_base_range_derivation"
	StatusPhasePredecessorConsumptionAncestry StatusPhase = "predecessor_consumption_ancestry"
)

// statusPhasesInOrder is the reporting order of the phases.
var statusPhasesInOrder = []StatusPhase{
	StatusPhaseRepositoryIdentityResolution,
	StatusPhaseSnapshotConstruction,
	StatusPhaseImplicitBaseRangeDerivation,
	StatusPhasePredecessorConsumptionAncestry,
}

// StatusPhaseTiming is the accumulated wall-clock time of one phase.
type StatusPhaseTiming struct {
	Phase      StatusPhase   `json:"phase"`
	Duration   time.Duration `json:"-"`
	DurationMs int64         `json:"duration_ms"`
	Count      int           `json:"count"`
	InFlight   bool          `json:"in_flight,omitempty"`
}

// StatusPhaseTimingSnapshot is a point-in-time copy of every phase timing.
type StatusPhaseTimingSnapshot struct {
	Phases      []StatusPhaseTiming `json:"phases"`
	ActivePhase StatusPhase         `json:"active_phase,omitempty"`
}

// StatusPhaseTimings collects phase durations. Only one phase is measured at a
// time; a phase started while another runs is ignored.
type StatusPhaseTimings struct {
	mu          sync.Mutex
	active      StatusPhase
	activeStart time.Time
	durations   map[StatusPhase]time.Duration
	counts      map[StatusPhase]int
	now         func() time.Time
}

// NewStatusPhaseTimings returns an empty collector using the wall clock.
func NewStatusPhaseTimings() *StatusPhaseTimings {
	return &StatusPhaseTimings{
		durations: map[StatusPhase]time.Duration{},
		counts:    map[StatusPhase]int{},
		now:       time.Now,
	}
}

func ttNoopStop() {}

// Start begins measuring phase and returns the function that ends it.
func (timings *StatusPhaseTimings) Start(phase StatusPhase) func() {
	if timings == nil {
		return ttNoopStop
	}
	timings.mu.Lock()
	defer timings.mu.Unlock()
	if timings.active != "" {
		return ttNoopStop
	}
	timings.active = phase
	timings.activeStart = timings.now()
	timings.counts[phase]++
	return func() {
		timings.mu.Lock()
		defer timings.mu.Unlock()
		if timings.active != phase {
			return
		}
		timings.durations[phase] += timings.now().Sub(timings.activeStart)
		timings.active = ""
	}
}

// Snapshot copies the current timings, including the running phase so far.
func (timings *StatusPhaseTimings) Snapshot() StatusPhaseTimingSnapshot {
	if timings == nil {
		return StatusPhaseTimingSnapshot{}
	}
	timings.mu.Lock()
	defer timings.mu.Unlock()
	snapshot := StatusPhaseTimingSnapshot{ActivePhase: timings.active}
	for _, phase := range statusPhasesInOrder {
		timing := StatusPhaseTiming{Phase: phase, Duration: timings.durations[phase], Count: timings.counts[phase]}
		if timings.active == phase {
			timing.Duration += timings.now().Sub(timings.activeStart)
			timing.InFlight = true
		}
		timing.DurationMs = timing.Duration.Milliseconds()
		snapshot.Phases = append(snapshot.Phases, timing)
	}
	return snapshot
}

// FormatSummary renders the snapshot as one diagnostic line.
func (snapshot StatusPhaseTimingSnapshot) FormatSummary() string {
	parts := make([]string, 0, len(snapshot.Phases))
	for _, timing := range snapshot.Phases {
		switch {
		case timing.Count == 0:
			parts = append(parts, fmt.Sprintf("%s=[not measured]", timing.Phase))
		case timing.InFlight:
			parts = append(parts, fmt.Sprintf("%s=%dms[in_flight]", timing.Phase, timing.DurationMs))
		default:
			parts = append(parts, fmt.Sprintf("%s=%dms", timing.Phase, timing.DurationMs))
		}
	}
	return "status_phase_timings: " + strings.Join(parts, " ")
}

type statusPhaseTimingsContextKey struct{}

// WithStatusPhaseTimings attaches a collector to ctx.
func WithStatusPhaseTimings(ctx context.Context, timings *StatusPhaseTimings) context.Context {
	return context.WithValue(ctx, statusPhaseTimingsContextKey{}, timings)
}

// StatusPhaseTimingsFromContext returns the collector attached to ctx, if any.
func StatusPhaseTimingsFromContext(ctx context.Context) *StatusPhaseTimings {
	if ctx == nil {
		return nil
	}
	timings, _ := ctx.Value(statusPhaseTimingsContextKey{}).(*StatusPhaseTimings)
	return timings
}

// StartStatusPhase starts phase on the collector carried by ctx, or does
// nothing when there is none.
func StartStatusPhase(ctx context.Context, phase StatusPhase) func() {
	return StatusPhaseTimingsFromContext(ctx).Start(phase)
}
