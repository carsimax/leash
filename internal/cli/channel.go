package cli

import (
	"fmt"
	"os"
	"strings"
)

// InstallChannel is the release channel an install follows. The beta channel
// builds Engram from its main branch instead of using a released binary.
type InstallChannel string

const (
	ChannelStable InstallChannel = "stable"
	ChannelBeta   InstallChannel = "beta"
	channelEnvVar                = "LSH_CHANNEL"
)

// ResolveInstallChannel picks the channel from the flag, then from
// LSH_CHANNEL, then the stable default. Values are compared without case;
// nightly is an alias for beta.
func ResolveInstallChannel(flagValue string) (InstallChannel, error) {
	value := strings.TrimSpace(flagValue)
	if value == "" {
		value = strings.TrimSpace(os.Getenv(channelEnvVar))
	}
	switch strings.ToLower(value) {
	case "", string(ChannelStable):
		return ChannelStable, nil
	case string(ChannelBeta), "nightly":
		return ChannelBeta, nil
	}
	// refusal:by-design operator-knowledge: the operator typed the channel and the message lists every accepted value.
	return "", fmt.Errorf("unsupported channel %q (use stable, beta, or nightly)", value)
}

// IsBeta reports whether c is exactly the beta channel.
func (c InstallChannel) IsBeta() bool {
	return c == ChannelBeta
}
