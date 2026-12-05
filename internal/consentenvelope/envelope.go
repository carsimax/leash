// Package consentenvelope holds the generic part of a blocking consent
// question (why input is needed, the grant and decline choices, and the
// documented way out) and checks that it is complete. Each consumer keeps
// its own identity checks beside its builder.
package consentenvelope

import (
	"errors"
	"fmt"
)

// Choice is one answer the human can give. Its JSON keys and their order are
// shipped contract bytes.
type Choice struct {
	Answer     string `json:"answer"`
	Label      string `json:"label"`
	Effect     string `json:"effect"`
	Invocation string `json:"invocation"`
}

// OffPath documents a way out that is not one of the choices. Its JSON keys
// and their order are shipped contract bytes.
type OffPath struct {
	Note    string `json:"note"`
	Command string `json:"command"`
}

// Core is the generic envelope. Its zero value is deliberately incomplete.
type Core struct {
	Headline string
	Reason   string
	Value    string
	Evidence []string
	Choices  []Choice
	OffPath  OffPath
}

// ValidateCompleteness returns the first rule the envelope breaks, or nil.
// Exactly two choices are required: the grant, then the decline, identified
// by the caller's answer tokens. Nothing is trimmed or defaulted, and a nil
// Evidence is rejected on purpose: it would encode as null instead of [].
//
// Every failure below is marked by-design for the same reason: the program
// that validates the envelope is the one that built it, so the remedy is a
// code change and there is no command a user could run instead.
func (core Core) ValidateCompleteness(grantedAnswer, declinedAnswer string) error {
	if core.Headline == "" || core.Reason == "" || core.Value == "" || core.Evidence == nil {
		return errors.New("consent question must state why input is required") // refusal:by-design world-action: the builder left the rationale out; only a code change supplies it.
	}
	if len(core.Choices) != 2 || core.Choices[0].Answer != grantedAnswer || core.Choices[1].Answer != declinedAnswer {
		return errors.New("consent question requires exactly the granted and declined choices") // refusal:by-design world-action: the builder emitted the wrong choice set; only a code change corrects it.
	}
	for i := range core.Choices {
		choice := &core.Choices[i]
		if choice.Label == "" || choice.Effect == "" {
			return fmt.Errorf("consent choice %q is incomplete", choice.Answer) // refusal:by-design world-action: the builder left a choice without label or effect; only a code change fills it in.
		}
		if choice.Invocation == "" {
			return fmt.Errorf("consent choice %q does not name a runnable invocation", choice.Answer) // refusal:by-design world-action: the builder attached no command to the choice; only a code change adds one.
		}
	}
	if core.OffPath.Note == "" || core.OffPath.Command == "" {
		return errors.New("consent question must document the deliberate off path") // refusal:by-design world-action: the builder omitted the off path; only a code change documents it.
	}
	return nil
}
