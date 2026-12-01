package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// One retired SDD file was rendered by Go code, with no golden:
// Claude Code's lazy skills/_shared/sdd-orchestrator-workflow.md
// (v1.43.3 to v3.7.0), written by writeClaudeLazySDDWorkflow. Until
// v2.6.0 it carried the user's model assignments: it is replayed with
// none and with every model preset the release offered, so a table the
// user customized stays unproven.
//
// The generator replays each release's own writer: it extracts the release's
// internal tree, adds a test that calls the exact expression the release used,
// and runs it offline (GOPROXY=off, GOTOOLCHAIN=local, -mod=readonly). The
// local module cache must already hold the release's dependencies; when it
// does not, the generator exits with replayUnavailableExit instead of
// fetching them. Releases whose render inputs are
// byte-identical share one replay.
const (
	claudeModelFile   = "internal/model/claude_model.go"
	claudeWorkflowKey = "skills/_shared/sdd-orchestrator-workflow.md"
	replayTestFile    = "zz_gentle_ai_replay_test.go"
	// replayUnavailableExit is the exit code for a replay whose modules are
	// missing from the local cache, distinct from a generation failure.
	replayUnavailableExit = 3
	offlineModuleMiss     = "module lookup disabled by GOPROXY=off"
)

var (
	sessionPreflight   = "prompt, lazyWorkflow, workflows, err := prepareSessionPreflight(homeDir, adapter, opts)"
	promptReassignment = regexp.MustCompile(`(?m)^\s*prompt\s*(?:=|\+=)[^=]`)
	modulePath         = regexp.MustCompile(`(?m)^module (\S+)$`)

	claudeWriter           = "func writeClaudeLazySDDWorkflow("
	claudeAssignmentWriter = "func writeClaudeLazySDDWorkflow(homeDir string, adapter agents.Adapter, legacyAssignments map[string]model.ClaudeModelAlias, phaseAssignments map[string]model.ClaudePhaseAssignment) (InjectionResult, error) {"
	claudePlainWriter      = "func writeClaudeLazySDDWorkflow(homeDir string, adapter agents.Adapter) (InjectionResult, error) {"
	claudePreparedWriter   = "func writeClaudeLazySDDWorkflow(homeDir string, adapter agents.Adapter, prepared ...string) (InjectionResult, error) {"
	// Releases with the prepared writer passed it the lazy workflow their
	// session preflight rendered with no options.
	claudePreparedCall = "writeClaudeLazySDDWorkflow(homeDir, adapter, lazyWorkflow)"
	claudeLazyRender   = "lazy, err = renderClaudeSessionPreflight()"
	claudePreset       = regexp.MustCompile(`(?m)^func (ClaudeModelPreset[A-Za-z0-9]+)\(\) map\[string\]ClaudeModelAlias \{$`)
)

type replayGroup struct {
	tags []string
	pkg  string
	// test is the replay test source with the module path still to fill in.
	test string
	dir  string
	// outputs maps an output file name to every distinct render.
	outputs map[string][]string
}

type replayHarvest struct {
	claude []*replayGroup
	byKey  map[string]*replayGroup
	tmp    string
}

func newReplayHarvest() *replayHarvest {
	return &replayHarvest{byKey: map[string]*replayGroup{}}
}

// collect classifies one release's Claude Code workflow writer.
func (h *replayHarvest) collect(tag string, files map[string]string) {
	if blob, ok := files[sddInjectFile]; ok && strings.Contains(cachedBlob(blob), claudeWriter) {
		h.collectClaude(tag, files, cachedBlob(blob))
	}
}

// collectClaude replays the release's writeClaudeLazySDDWorkflow with every
// argument its installer passed for an install without custom assignments.
func (h *replayHarvest) collectClaude(tag string, files map[string]string, inject string) {
	var calls []string
	helper := ""
	switch {
	case strings.Contains(inject, claudeAssignmentWriter):
		blob, ok := files[claudeModelFile]
		presets := claudePreset.FindAllStringSubmatch(cachedBlob(blob), -1)
		if !ok || len(presets) == 0 {
			fail("%s: no Claude model presets in %s; update the generator", tag, claudeModelFile)
		}
		calls = append(calls, "writeClaudeLazySDDWorkflow(home, adapter, nil, nil)")
		for _, preset := range presets {
			calls = append(calls, "writeClaudeLazySDDWorkflow(home, adapter, model."+preset[1]+"(), nil)")
		}
	case strings.Contains(inject, claudePlainWriter):
		calls = append(calls, "writeClaudeLazySDDWorkflow(home, adapter)")
	case strings.Contains(inject, claudePreparedWriter):
		if strings.Count(inject, claudePreparedCall) != 1 || strings.Count(inject, sessionPreflight) != 1 || strings.Count(inject, claudeLazyRender) != 1 {
			fail("%s: the Claude Code workflow is not the session preflight render; update the generator", tag)
		}
		calls = append(calls, "gentleAIReplayPrepared(home, adapter)")
		helper = claudeReplayPrepared
	default:
		fail("%s: the Claude Code workflow writer is not recognized; update the generator", tag)
	}
	var b strings.Builder
	for _, call := range calls {
		fmt.Fprintf(&b, "\t\tfunc(home string) (InjectionResult, error) { return %s },\n", call)
	}
	h.group(tag, "./internal/components/sdd", fmt.Sprintf(claudeReplayTest, b.String(), helper), "internal/components", "internal/assets", "internal/model", "internal/agents")
}

// group files tag under the replay of its render inputs: the test and every
// tree the writer reads.
func (h *replayHarvest) group(tag, pkg, test string, trees ...string) {
	args := []string{"rev-parse", tag + ":go.mod"}
	for _, tree := range trees {
		args = append(args, tag+":"+tree)
	}
	key := pkg + "\n" + test + "\n" + git(args...)
	if g := h.byKey[key]; g != nil {
		g.tags = append(g.tags, tag)
		return
	}
	g := &replayGroup{tags: []string{tag}, pkg: pkg, test: test}
	h.byKey[key] = g
	h.claude = append(h.claude, g)
}

// run replays every Claude Code workflow group once.
func (h *replayHarvest) run() {
	var err error
	if h.tmp, err = os.MkdirTemp("", "gen-sdd-replay-"); err != nil {
		fail("replay workspace: %v", err)
	}
	cleanups = append(cleanups, func() { _ = os.RemoveAll(h.tmp) })
	for i, g := range h.claude {
		g.dir = filepath.Join(h.tmp, strconv.Itoa(i))
	}
	parallel(h.claude, func(g *replayGroup) { g.replay() })
}

// replay runs the group's test and records every render it writes.
func (g *replayGroup) replay() {
	extract(g.tags[0], g.dir)
	defer os.RemoveAll(g.dir)
	module := modulePath.FindStringSubmatch(readFile(filepath.Join(g.dir, "go.mod")))
	if module == nil {
		fail("%s: go.mod declares no module", g.tags[0])
	}
	test := strings.ReplaceAll(g.test, "{{MODULE}}", module[1])
	if err := os.WriteFile(filepath.Join(g.dir, filepath.FromSlash(strings.TrimPrefix(g.pkg, "./")), replayTestFile), []byte(test), 0o644); err != nil {
		fail("write replay test: %v", err)
	}
	out := filepath.Join(g.dir, "replay-out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		fail("create %s: %v", out, err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-vet=off", "-run", "^TestGentleAIReplay$", g.pkg)
	cmd.Dir = g.dir
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local", "GOFLAGS=-mod=readonly", "GOWORK=off", "GENTLE_AI_REPLAY_OUT="+out)
	if output, err := cmd.CombinedOutput(); err != nil {
		if strings.Contains(string(output), offlineModuleMiss) {
			exit(replayUnavailableExit, "%s: replay %s needs modules missing from the local module cache, and replays run offline (GOPROXY=off); fill the cache once with network access (for example `go mod download` in a checkout of %s), then rerun\n%s", g.tags[0], g.pkg, g.tags[0], output)
		}
		fail("%s: replay %s: %v\n%s", g.tags[0], g.pkg, err, output)
	}
	if g.outputs == nil {
		g.outputs = map[string][]string{}
	}
	err := filepath.WalkDir(out, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		render := readFile(path)
		if name := entry.Name(); !slices.Contains(g.outputs[name], render) {
			g.outputs[name] = append(g.outputs[name], render)
		}
		return nil
	})
	if err != nil || len(g.outputs) == 0 {
		fail("%s: replay %s wrote no render: %v", g.tags[0], g.pkg, err)
	}
}

// register adds every render to the asset registry in release order.
func (h *replayHarvest) register(tags []string, assets *assetHarvest) {
	groupOf := map[string]*replayGroup{}
	for _, g := range h.claude {
		for _, tag := range g.tags {
			groupOf[tag] = g
		}
	}
	for _, tag := range tags {
		if g := groupOf[tag]; g != nil {
			for _, render := range g.outputs["claude"] {
				assets.add(claudeWorkflowKey, render, tag)
			}
		}
	}
	fmt.Fprintf(os.Stderr, "gen-sdd-agent-digests: replayed %d Claude Code workflow writers\n", len(h.claude))
}

func parallel(groups []*replayGroup, run func(*replayGroup)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(4, runtime.NumCPU()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				run(groups[i])
			}
		}()
	}
	for i := range groups {
		next <- i
	}
	close(next)
	wg.Wait()
}

// extract writes tag's module files and internal tree, without tests, to dir.
func extract(tag, dir string) {
	archive := gitBytes("archive", "--format=tar", tag, "--", "go.mod", "go.sum", "internal", ":(exclude)*_test.go")
	reader := tar.NewReader(bytes.NewReader(archive))
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			fail("%s: read archive: %v", tag, err)
		}
		path := filepath.Join(dir, filepath.FromSlash(header.Name))
		switch header.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(path, 0o755)
		case tar.TypeReg:
			if err = os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
				var data []byte
				if data, err = io.ReadAll(reader); err == nil {
					err = os.WriteFile(path, data, 0o644)
				}
			}
		}
		if err != nil {
			fail("%s: extract %s: %v", tag, header.Name, err)
		}
	}
}

func readFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		fail("read %s: %v", path, err)
	}
	return string(data)
}

const claudeReplayTest = `package sdd

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"{{MODULE}}/internal/agents/claude"
	"{{MODULE}}/internal/model"
)

var _ model.AgentID

// TestGentleAIReplay runs every writer call in a fresh home and records the
// lazy SDD workflow it wrote.
func TestGentleAIReplay(t *testing.T) {
	out := os.Getenv("GENTLE_AI_REPLAY_OUT")
	adapter := claude.NewAdapter()
	for i, write := range []func(home string) (InjectionResult, error){
%s	} {
		home := t.TempDir()
		if _, err := write(home); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(adapter.SkillsDir(home), "_shared", "sdd-orchestrator-workflow.md"))
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(out, strconv.Itoa(i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "claude"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
%s`

const claudeReplayPrepared = `
// gentleAIReplayPrepared passes the writer the workflow the session
// preflight rendered, as Inject did.
func gentleAIReplayPrepared(home string, adapter *claude.Adapter) (InjectionResult, error) {
	_, lazy, _, err := prepareSessionPreflight(home, adapter, InjectOptions{})
	if err != nil {
		return InjectionResult{}, err
	}
	return writeClaudeLazySDDWorkflow(home, adapter, lazy)
}
`
