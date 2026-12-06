package engram

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// slimFloor is the first Engram version whose MCP server carries the
// protocol in its own instructions, so the delivered text can be short.
var slimFloor = [3]int{1, 4, 0}

var engramVersionPattern = regexp.MustCompile(`^(?:engram\s+)?v?(\d+)\.(\d+)\.(\d+)$`)

// protocolAssetContent returns the embedded protocol asset with both
// sections.
func protocolAssetContent() string {
	return assets.MustRead("engram/protocol.md")
}

// extractProtocolSection returns the body of the named section of content.
func extractProtocolSection(content, name string) string {
	return filemerge.ExtractHTMLCommentSection(content, name)
}

func protocolFull() string { return extractProtocolSection(protocolAssetContent(), "full") }

func protocolSlim() string { return extractProtocolSection(protocolAssetContent(), "slim") }

// protocolFor returns the protocol text to deliver to agent.
func protocolFor(agent model.AgentID, opts InjectOptions) string {
	if IsVerifiedSlimAdapter(agent, opts.Version) {
		return protocolSlim()
	}
	return protocolFull()
}

// IsVerifiedSlimAdapter reports whether agent, running the given Engram
// version, gets the slim protocol.
func IsVerifiedSlimAdapter(agent model.AgentID, version string) bool {
	return agent == model.AgentClaudeCode && engramVersionMeetsFloor(version)
}

// engramVersionMeetsFloor reports whether version is a plain release number
// at or above the slim floor. Anything it cannot read is below the floor.
func engramVersionMeetsFloor(version string) bool {
	match := engramVersionPattern.FindStringSubmatch(strings.TrimSpace(version))
	if match == nil {
		return false
	}
	for i, floor := range slimFloor {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return false
		}
		if n != floor {
			return n > floor
		}
	}
	return true
}
