package reviewerprovider

import (
	"bytes"
	"context"
)

// Invocation carries the prompt bytes of one reviewer run. The bytes are
// opaque and copied at every boundary, so neither the caller nor an adapter
// can change what the other sees.
type Invocation struct {
	prompt []byte
}

// NewInvocation returns an invocation holding a copy of prompt.
func NewInvocation(prompt []byte) Invocation {
	return Invocation{prompt: bytes.Clone(prompt)}
}

// WithPrompt returns a new invocation holding a copy of prompt. The receiver
// is unchanged.
func (invocation Invocation) WithPrompt(prompt []byte) Invocation {
	return NewInvocation(prompt)
}

// Prompt returns a copy of the prompt bytes.
func (invocation Invocation) Prompt() []byte {
	return bytes.Clone(invocation.prompt)
}

// Adapter runs one reviewer invocation on a host and returns the raw output.
// It does not parse, validate or retry: that belongs to the caller.
type Adapter interface {
	Review(context.Context, Invocation) ([]byte, error)
}
