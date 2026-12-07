package cli

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// reviewSelfRecoveryFallbackActor is the actor recorded when no identity can
// be found anywhere.
const reviewSelfRecoveryFallbackActor = "lsh-self-recovery@localhost"

// reviewAuditActor derives who a self-recovery is recorded as. It never fails
// and never returns an empty actor; values carrying a line break are skipped.
func reviewAuditActor(ctx context.Context, root string) string {
	name := reviewGitConfigValue(ctx, root, "user.name")
	email := reviewGitConfigValue(ctx, root, "user.email")
	if name != "" && email != "" && r5AuditActorSafe(name) && r5AuditActorSafe(email) {
		return name + " <" + email + ">"
	}
	if email != "" && r5AuditActorSafe(email) {
		return email
	}
	for _, variable := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		if value := strings.TrimSpace(os.Getenv(variable)); value != "" && r5AuditActorSafe(value) {
			return value
		}
	}
	return reviewSelfRecoveryFallbackActor
}

func r5AuditActorSafe(value string) bool {
	return !strings.ContainsAny(value, "\r\n")
}

// reviewGitConfigValue reads one Git configuration value of root, trimmed;
// any failure reads as empty.
func reviewGitConfigValue(ctx context.Context, root, key string) string {
	output, err := exec.CommandContext(ctx, "git", "-C", root, "config", "--get", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}
