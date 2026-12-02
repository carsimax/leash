package guard

import (
	"strings"
	"testing"
)

// Ported from gentle-shell tests/destructive-command-guard.test.ts and
// tests/child-safety.test.ts. The sensitive-path cases of the first file belong
// to the sensitive.go rule and are not ported here.

func bashInput(cmd string) Input {
	return Input{ToolName: "Bash", ToolInput: map[string]any{"command": cmd}}
}

var destructiveCommands = []string{
	`psql -c 'DROP TABLE users'`,
	`mysql --execute='TRUNCATE TABLE users'`,
	`sqlite3 app.db 'DELETE FROM users;'`,
	`psql -c 'DELETE FROM users WHERE 1=1'`,
	`echo 'DROP DATABASE app' | psql`,
	`printf '%s' 'TRUNCATE users' | mysql`,
	`env MODE=test sudo -u postgres /usr/bin/psql -c 'DROP SCHEMA public CASCADE'`,
	`sh -c "echo ready; psql -c 'DROP TABLE users'"`,
	`echo ready && rm -fr -- ./data`,
	`find ./data -type f -delete`,
	`find ./data -type f -exec rm -rf {} +`,
	`find ./data -print0 | xargs -0 rm -rf`,
	"psql <<'SQL'\nDROP TABLE users;\nSQL",
	`sqlite3 app.db 'SELECT 1; /* maintenance */ DROP TABLE users'`,
	`timeout 30 bash -lc 'rm -r ./data'`,
	`echo ready || (rm -r ./data)`,
	`rm -r /var/app/data`,
	`git -C /repo reset --hard HEAD`,
	`git clean -fd`,
	`git push --force-with-lease origin main`,
	`git branch -D old`,
	`git restore .`,
	`sh -c "psql -c \"DROP TABLE users\""`,
	`bash -lc "rm -r \"./data\""`,
	`psql -c 'DELETE FROM "where"'`,
	"mysql -e 'DELETE FROM `where`'",
	`sqlite3 app.db 'DELETE FROM [where]'`,
	`psql -c 'DROP TABLE "where"'`,
	`find cache -exec echo {} \; -exec rm -r {} \;`,
	`find cache -execdir echo {} \; -execdir rm -r {} \;`,
	`sudo -n rm -r ./data`,
	`command -p psql -c 'DROP TABLE users'`,
	`env -u MODE sudo -u postgres psql -c 'DROP TABLE users'`,
	// reserved words, backticks and eval (gentle-pi#2285)
	`if true; then rm -rf data; fi`,
	`for d in a b; do rm -rf "$d"; done`,
	"echo `rm -rf data`",
	`eval 'rm -rf data'`,
	`if false; then :; else rm -rf data; fi`,
	`if false; then :; elif rm -rf data; then :; fi`,
	`while rm -rf data; do :; done`,
	`until rm -rf data; do :; done`,
	`if rm -rf data; then :; fi`,
	`{ rm -rf data; }`,
	`! rm -rf data`,
	`if true; then sudo rm -rf data; fi`,
	"echo \"now: `rm -rf data`\"",
	"echo `true; rm -rf data`",
	`eval "rm -rf data"`,
	`eval rm -rf data`,
	`eval -- 'rm -rf data'`,
	`command eval 'rm -rf data'`,
	`eval 'if true; then rm -rf data; fi'`,
	`eval 'git reset --hard'`,
	// child-safety extras
	`git rebase main`, `git checkout -- .`, `git stash clear`, `git push -f`,
	`sh -c 'git -C /repo reset --hard'`, `rm -r ';' /`, `git push ';' -f main`,
}

var harmlessCommands = []string{
	`pnpm test && pnpm run build`, `git status`, `git push origin main`,
	`psql -c 'SELECT * FROM users'`, `sqlite3 app.db 'DELETE FROM users WHERE id=7'`,
	`psql -c "SELECT 'DROP TABLE users'"`,
	`echo 'rm -rf ./data; DROP TABLE users'`, `printf '%s' 'TRUNCATE TABLE users'`,
	`echo "rm -rf /"`, `echo 'rm -rf /'`,
	`rg 'DROP TABLE' docs`, `rm ./one-file`, `find . -name '*.ts'`,
	"psql <<'SQL'\nSELECT 'DROP TABLE users';\nSQL",
	`git log --oneline`, `env X=1 echo 'rm -r ./data'`,
	`find . -exec echo 'DROP TABLE users' {} +`,
	`git push origin main && printf '%s' '-f'`,
	`echo ';' rm -r cache`,
	`echo \; rm -r cache`,
	`printf '%s ' ';' rm -r ./data`,
	`echo '|' rm -r cache`,
	`echo '&&' rm -r cache`,
	`echo ')' rm -r cache`,
	`psql -c 'DELETE FROM "where" WHERE id=7'`,
	`psql -c "SELECT \"where\", 'DROP TABLE users'"`,
	`find cache -exec echo {} \; -exec echo 'rm -r data' {} \;`,
	`if [ -f x ]; then echo ok; fi`, `for f in *; do cat "$f"; done`, "echo `date`", `eval "$(ssh-agent -s)"`,
	`grep "then rm -rf" x`, `echo 'then rm -rf data'`, "echo '`rm -rf data`'", "echo \\`rm -rf data\\`",
	`eval 'echo rm -rf data'`, `eval "$cmd"`, `while read -r line; do echo "$line"; done < x`,
	`if git diff --quiet; then git push origin main; fi`, "echo 'unterminated `rm -rf data'",
	"cat <<EOF\nrm -rf /\nEOF",
	"cat <<'EOF'\ngit reset --hard\nEOF",
}

func TestDestructiveRecognizesExecutableDestruction(t *testing.T) {
	for _, c := range destructiveCommands {
		ms := recognizeDestructiveCommands(c, 0)
		if len(ms) == 0 {
			t.Errorf("not recognized: %q", c)
		}
		for _, m := range ms {
			if m.TriggerIndex < 0 || m.TriggerIndex >= len(c) {
				t.Errorf("trigger index %d out of range: %q", m.TriggerIndex, c)
			}
		}
	}
}

func TestDestructiveLeavesOrdinaryCommandsAndProseUnchanged(t *testing.T) {
	for _, c := range harmlessCommands {
		if ms := recognizeDestructiveCommands(c, 0); len(ms) != 0 {
			t.Errorf("false positive %q: %+v", c, ms)
		}
		if d := checkDestructive(bashInput(c)); d.Action != Allow {
			t.Errorf("false positive decision %q: %+v", c, d)
		}
	}
}

func TestDestructiveQuotedProseNextToWrapperIsNotMatched(t *testing.T) {
	ms := recognizeDestructiveCommands(`echo 'rm -rf /'; env X=1 sh -c 'rm --recursive ./data'`, 0)
	if len(ms) != 1 || ms[0].Kind != kindFilesystem || ms[0].HardDeny {
		t.Fatalf("got %+v", ms)
	}
}

func TestDestructiveHardDenial(t *testing.T) {
	for _, c := range []string{
		`rm -fr /`, `rm -r "$HOME"`, `git -C /repo reset --hard`, `git push -f`, `git push ';' -f main`,
		`rm -r ';' /`, `rm -rf /tmp/tmp.abcdef1234 ~/foo`, `rm -rf /tmp/tmp.abcdef1234 /`,
		`if true; then rm -rf ~; fi`, `for d in a; do rm -rf /; done`, `{ rm -rf "$HOME"; }`, `! rm -rf ..`,
		"echo `rm -rf ~`", `eval 'rm -rf /'`, `while true; do rm -rf ~/foo; done`,
	} {
		hard := false
		for _, m := range recognizeDestructiveCommands(c, 0) {
			hard = hard || m.HardDeny
		}
		if !hard {
			t.Errorf("no hard denial: %q", c)
		}
	}
	for _, c := range []string{`if true; then rm -rf data; fi`, `for d in a b; do rm -rf "$d"; done`, "echo `rm -rf data`", `eval 'rm -rf data'`} {
		fs := false
		for _, m := range recognizeDestructiveCommands(c, 0) {
			fs = fs || m.Kind == kindFilesystem
			if m.HardDeny {
				t.Errorf("unexpected hard denial: %q", c)
			}
		}
		if !fs {
			t.Errorf("no filesystem match: %q", c)
		}
	}
}

func TestDestructiveRemovalTargets(t *testing.T) {
	targets := func(c string) [][]string {
		var out [][]string
		for _, m := range recognizeDestructiveCommands(c, 0) {
			out = append(out, m.RemovalTargets)
		}
		return out
	}
	eq := func(a, b [][]string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if strings.Join(a[i], "\x00") != strings.Join(b[i], "\x00") || (a[i] == nil) != (b[i] == nil) {
				return false
			}
		}
		return true
	}
	cases := []struct {
		c    string
		want [][]string
	}{
		{"rm -rf /tmp/tmp.abcdef1234 /tmp/x.log; git log -1", [][]string{{"/tmp/tmp.abcdef1234", "/tmp/x.log"}}},
		{"rm -r -f -- /tmp/tmp.abcdef1234", [][]string{{"/tmp/tmp.abcdef1234"}}},
		{"rm -rf /tmp/a && rm -r /tmp/b\n\nrm -r /tmp/c || true", [][]string{{"/tmp/a"}, {"/tmp/b"}, {"/tmp/c"}}},
		{"rm -rf /tmp/a; mv x /tmp/b; rm -rf /tmp/b", [][]string{{"/tmp/a"}, nil}},
	}
	for _, tc := range cases {
		if got := targets(tc.c); !eq(got, tc.want) {
			t.Errorf("%q: got %v want %v", tc.c, got, tc.want)
		}
	}
	for _, c := range []string{
		`sudo rm -rf /tmp/tmp.abcdef1234`, `env rm -rf /tmp/tmp.abcdef1234`, `X=1 rm -rf /tmp/tmp.abcdef1234`,
		`xargs rm -rf /tmp/tmp.abcdef1234`, `/bin/rm -rf /tmp/tmp.abcdef1234`, `sh -c 'rm -rf /tmp/tmp.abcdef1234'`,
		`find /tmp -name tmp.abcdef1234 -exec rm -rf {} +`, `rm -rf "$TMPDIR/x"`, `rm -rf '/tmp/tmp.abcdef1234'`,
		`rm -rf --no-preserve-root /tmp/tmp.abcdef1234`, `rm -rf`,
		`mv x /tmp/tmp.abcdef1234 && rm -rf /tmp/tmp.abcdef1234`, `(rm -rf /tmp/tmp.abcdef1234)`,
		`rm -rf /tmp/tmp.abcdef1234 & true`, `rm -rf /tmp/tmp.abcdef1234 | cat`,
		`{ rm -rf /tmp/tmp.abcdef1234; }`, `if true; then rm -rf /tmp/tmp.abcdef1234; fi`,
		"echo `rm -rf /tmp/tmp.abcdef1234`", `eval 'rm -rf /tmp/tmp.abcdef1234'`, `eval rm -rf /tmp/tmp.abcdef1234`,
	} {
		ms := recognizeDestructiveCommands(c, 0)
		if len(ms) == 0 {
			t.Errorf("not recognized: %q", c)
		}
		for _, m := range ms {
			if m.RemovalTargets != nil {
				t.Errorf("unexpected removal targets %v: %q", m.RemovalTargets, c)
			}
		}
	}
}

func TestDestructiveDataArgumentRanges(t *testing.T) {
	if r := dataArgumentRanges(`echo "git reset --hard"`); len(r) == 0 {
		t.Error("echo argument should be a data range")
	}
	for _, c := range []string{"echo `date`", `bash -c 'echo hi'`, `./run.sh git reset --hard`} {
		if r := dataArgumentRanges(c); len(r) != 0 {
			t.Errorf("opaque command %q must yield no ranges, got %v", c, r)
		}
	}
}

func TestDestructiveDepthLimit(t *testing.T) {
	c := `rm -rf data`
	for i := 0; i < 4; i++ {
		c = "sh -c '" + strings.ReplaceAll(c, "'", `'\''`) + "'"
	}
	if len(recognizeDestructiveCommands(c, 0)) == 0 {
		t.Error("depth 4 nesting must be recognized")
	}
	c = "sh -c '" + strings.ReplaceAll(c, "'", `'\''`) + "'"
	if len(recognizeDestructiveCommands(c, 0)) != 0 {
		t.Error("depth 5 nesting must not be recognized")
	}
}

func TestDestructiveDecision(t *testing.T) {
	cases := []struct {
		cmd  string
		want Action
	}{
		{`rm -rf /`, Deny},
		{`rm -rf ~/foo`, Deny},
		{`rm -rf "$HOME"`, Deny},
		{`git reset --hard`, Deny},
		{`git push --force origin main`, Deny},
		{`git clean -fd`, Deny},
		{`chmod -R 777 /srv`, Deny},
		{`chown -R me /srv`, Deny},
		{`psql -c 'DROP TABLE users'`, Allow},
		{`rm -r ./data`, Allow},
		{`find . -delete`, Allow},
		{`git branch -D old`, Allow},
		{`git restore .`, Allow},
		{`git rebase main`, Allow},
		{`echo "git reset --hard"`, Allow},
		{`echo "chmod -R 777 /"`, Allow},
		{`git push origin main`, Allow},
		{`pnpm test`, Allow},
	}
	for _, tc := range cases {
		d := checkDestructive(bashInput(tc.cmd))
		if d.Action != tc.want {
			t.Errorf("%q: got %q want %q", tc.cmd, d.Action, tc.want)
		}
		if tc.want != Allow {
			if !strings.HasPrefix(d.Reason, "lsh safety policy blocked") || !strings.HasSuffix(d.Reason, "Ask the user for an explicit safer plan.") {
				t.Errorf("%q: bad reason %q", tc.cmd, d.Reason)
			}
		}
		if e := Evaluate(bashInput(tc.cmd)); e.Action != tc.want {
			t.Errorf("Evaluate %q: got %q want %q", tc.cmd, e.Action, tc.want)
		}
	}
}

func TestDestructiveActsOnBashOnly(t *testing.T) {
	in := Input{ToolName: "Write", ToolInput: map[string]any{"command": "rm -rf /", "content": "rm -rf /"}}
	if d := checkDestructive(in); d.Action != Allow {
		t.Errorf("non-Bash tool must be ignored, got %+v", d)
	}
	if d := checkDestructive(Input{ToolName: "Bash"}); d.Action != Allow {
		t.Errorf("missing command must be ignored, got %+v", d)
	}
}

func TestChildSafetyDeniesEveryRecognizedDestructiveCommand(t *testing.T) {
	for _, c := range destructiveCommands {
		in := bashInput(c)
		in.AgentID = "agent-1"
		d := checkDestructive(in)
		if d.Action != Deny {
			t.Errorf("child must be denied %q, got %q", c, d.Action)
			continue
		}
		if !strings.Contains(d.Reason, "children cannot authorize data loss") || !strings.HasPrefix(d.Reason, "lsh safety policy blocked") || !strings.HasSuffix(d.Reason, "Ask the user for an explicit safer plan.") {
			t.Errorf("bad child reason %q", d.Reason)
		}
		if e := Evaluate(in); e.Action != Deny {
			t.Errorf("Evaluate child %q: %q", c, e.Action)
		}
	}
}

func TestChildSafetyLeavesOrdinaryCommandsAlone(t *testing.T) {
	for _, c := range append([]string{`pnpm test`}, harmlessCommands...) {
		in := bashInput(c)
		in.AgentID = "agent-1"
		if d := checkDestructive(in); d.Action != Allow {
			t.Errorf("child false positive %q: %+v", c, d)
		}
	}
}

// Super-YOLO: the primary session runs non-catastrophic destructive commands
// without confirmation; only subagents are denied.
func TestPrimarySessionAllowsNonCatastrophicDestructive(t *testing.T) {
	for _, c := range []string{`psql -c 'DROP TABLE users'`, `echo ok && rm -rf ./data`, `git restore .`} {
		if d := checkDestructive(bashInput(c)); d.Action != Allow {
			t.Errorf("primary %q: got %q want allow", c, d.Action)
		}
	}
}
