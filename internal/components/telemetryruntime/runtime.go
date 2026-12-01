// Package telemetryruntime owns native runtime event adapters.
package telemetryruntime

import (
	"errors"

	"github.com/gentleman-programming/gentle-ai/v5/internal/telemetry"
)

var errEnvelope = errors.New("invalid runtime envelope")

func allowed(home string, getenv func(string) string) bool {
	if !telemetry.Decide(getenv, telemetry.State{Enabled: true}).Enabled {
		return false
	}
	state, err := telemetry.LoadPolicyState(home)
	return err == nil && state.NoticeShown && telemetry.Decide(getenv, state).Enabled
}
