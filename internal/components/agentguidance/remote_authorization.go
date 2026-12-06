package agentguidance

import (
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

const (
	remoteAuthorizationSectionID = "remote-authorization"
	remoteAuthorizationAsset     = "generic/remote-authorization-contract.md"
)

// InjectRemoteAuthorization returns prompt with the remote authorization
// contract as its managed section: replaced in place when the section is
// already there, appended otherwise. Applying it twice changes nothing.
func InjectRemoteAuthorization(prompt string) string {
	contract := strings.TrimSpace(assets.MustRead(remoteAuthorizationAsset))
	return filemerge.InjectMarkdownSection(prompt, remoteAuthorizationSectionID, contract)
}
