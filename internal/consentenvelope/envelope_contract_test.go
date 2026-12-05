package consentenvelope

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

const (
	whyRequiredMessage = "consent question must state why input is required"
	choiceSetMessage   = "consent question requires exactly the granted and declined choices"
	offPathMessage     = "consent question must document the deliberate off path"
)

// completeCore returns an envelope that passes with the given answer tokens.
func completeCore(granted, declined string) Core {
	return Core{
		Headline: "Headline",
		Reason:   "Reason",
		Value:    "Value",
		Evidence: []string{},
		Choices: []Choice{
			{Answer: granted, Label: "Grant", Effect: "Grants once.", Invocation: "lsh example --consent granted"},
			{Answer: declined, Label: "Decline", Effect: "Declines.", Invocation: "lsh example --consent declined"},
		},
		OffPath: OffPath{Note: "The documented alternative.", Command: "lsh example off"},
	}
}

func TestValidateCompletenessMessagesAndPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Core)
		want   string
	}{
		{"complete", func(*Core) {}, ""},
		{"zero value", func(c *Core) { *c = Core{} }, whyRequiredMessage},
		{"empty headline", func(c *Core) { c.Headline = "" }, whyRequiredMessage},
		{"empty reason", func(c *Core) { c.Reason = "" }, whyRequiredMessage},
		{"empty value", func(c *Core) { c.Value = "" }, whyRequiredMessage},
		{"nil evidence", func(c *Core) { c.Evidence = nil }, whyRequiredMessage},
		{"evidence elements are not inspected", func(c *Core) { c.Evidence = []string{"", " "} }, ""},
		{"whitespace-only texts pass", func(c *Core) {
			c.Headline, c.Reason, c.Value = " ", "\t", "\n"
			c.Choices[0].Label, c.Choices[0].Effect, c.Choices[0].Invocation = " ", " ", " "
			c.OffPath = OffPath{Note: " ", Command: " "}
		}, ""},

		{"nil choices", func(c *Core) { c.Choices = nil }, choiceSetMessage},
		{"no choices", func(c *Core) { c.Choices = []Choice{} }, choiceSetMessage},
		{"one choice", func(c *Core) { c.Choices = c.Choices[:1] }, choiceSetMessage},
		{"three choices", func(c *Core) { c.Choices = append(c.Choices, c.Choices[1]) }, choiceSetMessage},
		{"swapped order", func(c *Core) { c.Choices[0], c.Choices[1] = c.Choices[1], c.Choices[0] }, choiceSetMessage},
		{"wrong granted token", func(c *Core) { c.Choices[0].Answer = "Granted" }, choiceSetMessage},
		{"wrong declined token", func(c *Core) { c.Choices[1].Answer = "" }, choiceSetMessage},

		{"first label empty", func(c *Core) { c.Choices[0].Label = "" }, `consent choice "granted" is incomplete`},
		{"first effect empty", func(c *Core) { c.Choices[0].Effect = "" }, `consent choice "granted" is incomplete`},
		{"second label empty", func(c *Core) { c.Choices[1].Label = "" }, `consent choice "declined" is incomplete`},
		{"second effect empty", func(c *Core) { c.Choices[1].Effect = "" }, `consent choice "declined" is incomplete`},
		{"first invocation empty", func(c *Core) { c.Choices[0].Invocation = "" }, `consent choice "granted" does not name a runnable invocation`},
		{"second invocation empty", func(c *Core) { c.Choices[1].Invocation = "" }, `consent choice "declined" does not name a runnable invocation`},

		{"off-path note empty", func(c *Core) { c.OffPath.Note = "" }, offPathMessage},
		{"off-path command empty", func(c *Core) { c.OffPath.Command = "" }, offPathMessage},

		{"rationale outranks everything", func(c *Core) {
			c.Headline, c.Choices, c.OffPath = "", nil, OffPath{}
		}, whyRequiredMessage},
		{"choice set outranks choice content and off path", func(c *Core) {
			c.Choices = []Choice{{Answer: "granted"}}
			c.OffPath = OffPath{}
		}, choiceSetMessage},
		{"label outranks invocation within one choice", func(c *Core) {
			c.Choices[0].Label, c.Choices[0].Invocation = "", ""
		}, `consent choice "granted" is incomplete`},
		{"first choice invocation outranks second choice label", func(c *Core) {
			c.Choices[0].Invocation, c.Choices[1].Label = "", ""
		}, `consent choice "granted" does not name a runnable invocation`},
		{"choice content outranks off path", func(c *Core) {
			c.Choices[1].Invocation, c.OffPath = "", OffPath{}
		}, `consent choice "declined" does not name a runnable invocation`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := completeCore("granted", "declined")
			tc.mutate(&core)
			err := core.ValidateCompleteness("granted", "declined")
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if errors.Unwrap(err) != nil {
				t.Fatalf("error %v wraps %v, want a plain error", err, errors.Unwrap(err))
			}
		})
	}
}

func TestValidateCompletenessUsesTheCallerTokens(t *testing.T) {
	const yes, no = "yes \"please\"\n", "no"
	core := completeCore(yes, no)
	if err := core.ValidateCompleteness(yes, no); err != nil {
		t.Fatalf("custom tokens rejected: %v", err)
	}
	if err := core.ValidateCompleteness("granted", "declined"); err == nil || err.Error() != choiceSetMessage {
		t.Fatalf("built-in tokens must not exist; error = %v", err)
	}

	core.Choices[0].Effect = ""
	const want = `consent choice "yes \"please\"\n" is incomplete`
	if err := core.ValidateCompleteness(yes, no); err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}

	same := completeCore("same", "same")
	if err := same.ValidateCompleteness("same", "same"); err != nil {
		t.Fatalf("equal tokens rejected: %v", err)
	}
}

func TestValidateCompletenessDoesNotMutateTheReceiver(t *testing.T) {
	for _, mutate := range []func(*Core){
		func(*Core) {},
		func(c *Core) { c.Choices[1].Invocation = "" },
		func(c *Core) { c.Choices = append(c.Choices, Choice{Answer: "third"}) },
	} {
		core := completeCore("granted", "declined")
		core.Evidence = []string{"one", "two"}
		mutate(&core)
		snapshot := core
		snapshot.Evidence = append([]string(nil), core.Evidence...)
		snapshot.Choices = append([]Choice(nil), core.Choices...)

		_ = core.ValidateCompleteness("granted", "declined")
		if !reflect.DeepEqual(core, snapshot) {
			t.Fatalf("receiver changed:\n got %+v\nwant %+v", core, snapshot)
		}
	}
}

func TestChoiceAndOffPathJSONContract(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		want  string
	}{
		{
			"choice",
			Choice{Answer: "granted", Label: "Grant", Effect: "Grants once.", Invocation: "lsh example --consent granted"},
			`{"answer":"granted","label":"Grant","effect":"Grants once.","invocation":"lsh example --consent granted"}`,
		},
		{"zero choice keeps empty strings", Choice{}, `{"answer":"","label":"","effect":"","invocation":""}`},
		{
			"off path",
			OffPath{Note: "The documented alternative.", Command: "lsh example off"},
			`{"note":"The documented alternative.","command":"lsh example off"}`,
		},
		{"zero off path keeps empty strings", OffPath{}, `{"note":"","command":""}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.value)
			if err != nil || string(got) != tc.want {
				t.Fatalf("Marshal = %s, %v; want %s", got, err, tc.want)
			}
			// The same bytes must decode back to the same value.
			back := reflect.New(reflect.TypeOf(tc.value))
			if err := json.Unmarshal(got, back.Interface()); err != nil || !reflect.DeepEqual(back.Elem().Interface(), tc.value) {
				t.Fatalf("round trip = %+v, %v", back.Elem().Interface(), err)
			}
		})
	}
}
