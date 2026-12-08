# Package `internal/planner` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/planner`

## 1. Purpose

Turns a user's selection (agents and components) into an install plan: it
adds the components the selected ones depend on, puts all of them in a
deterministic install order, separates supported from unsupported agents, and
builds the summary shown on the review screen. Pure computation: no
filesystem, environment, process or clock access, no goroutines.

Imports: standard library (`errors`, `fmt`, `slices`), `internal/model`
(ID types and `Selection`), `internal/catalog` (`IsSupportedAgent` only),
`internal/system` (`PlatformProfile` only).

### Importers

| Importer | Identifiers used |
|---|---|
| `internal/cli/run.go` | `NewResolver`, `MVPGraph`, `ResolvedPlan`, `BuildReviewPayload`, `ReviewPayload`, `PlatformDecisionFromProfile` |
| `internal/cli/sync.go` | `NewResolver`, `MVPGraph` |
| `internal/cli/dryrun.go` | `PlatformDecision` |
| `internal/app/app.go` | `ResolvedPlan`, `PlatformDecisionFromProfile` |
| `internal/tui/model.go` | `NewResolver`, `MVPGraph`, `ResolvedPlan`, `BuildReviewPayload`, `ReviewPayload` |
| `internal/tui/screens/review.go` | `ReviewPayload` |
| `internal/tui/screens/dependency_tree.go` | `ResolvedPlan` |
| tests in `internal/cli`, `internal/app`, `internal/tui` | the above plus `ComponentAction`; they build `ResolvedPlan`, `ReviewPayload`, `PlatformDecision`, `ComponentAction` as keyed literals and read every field |

`Graph`, `NewGraph`, `TopologicalSort`, `SoftOrderingConstraints`,
`ErrDependencyCycle` and the `Resolver` interface name are used only inside
the package and its tests; they stay exported.

## 2. Exported API

```go
type Graph struct { /* no exported fields */ }
func NewGraph(dependencies map[model.ComponentID][]model.ComponentID) Graph
func (g Graph) Has(component model.ComponentID) bool
func (g Graph) DependenciesOf(component model.ComponentID) []model.ComponentID
func MVPGraph() Graph
func SoftOrderingConstraints() [][2]model.ComponentID

var ErrDependencyCycle = errors.New("dependency cycle detected")
func TopologicalSort(dependencies map[model.ComponentID][]model.ComponentID) ([]model.ComponentID, error)

type Resolver interface {
	Resolve(selection model.Selection) (ResolvedPlan, error)
}
func NewResolver(graph Graph) Resolver

type ResolvedPlan struct {
	Agents            []model.AgentID
	UnsupportedAgents []model.AgentID
	OrderedComponents []model.ComponentID
	AddedDependencies []model.ComponentID
	PlatformDecision  PlatformDecision
}

type PlatformDecision struct {
	OS        string
	Supported bool
}
func PlatformDecisionFromProfile(profile system.PlatformProfile) PlatformDecision

type ComponentAction struct {
	ID     model.ComponentID
	Action string
}

type ReviewPayload struct {
	Agents            []model.AgentID
	UnsupportedAgents []model.AgentID
	Persona           model.PersonaID
	Preset            model.PresetID
	Components        []ComponentAction
	AddedDependencies []model.ComponentID
	PlatformDecision  PlatformDecision
	Skills            []model.SkillID
	StrictTDD         bool
	HasSDD            bool
}
func BuildReviewPayload(selection model.Selection, resolved ResolvedPlan) ReviewPayload
```

`Graph` has value-receiver methods and its zero value is a valid empty graph.
`PlatformDecision` must stay comparable with `==` (tests compare it).
`ComponentAction.Action` takes exactly two values: `"selected"` and
`"auto-dependency"`.

Unexported identifier required by existing tests (`order_test.go`, internal
package):

```go
func applySoftOrdering(ordered []model.ComponentID, pairs [][2]model.ComponentID) []model.ComponentID
```

Existing tests declare no package-level helper names. Contract tests live in
`package planner_test` and declare `ids` and `depMap` there (no collision).

Component IDs referred to below (from `internal/model`): `engram`, `sdd`,
`skills`, `persona`, `permissions`; outside the built-in graph: `gga`,
`context7`.

## 3. Behavior

### 3.1 `Graph`

`NewGraph` takes a snapshot of the map: later changes to the caller's map or
to its slices do not affect the graph. A key with a nil or empty list is a
known component without dependencies. `nil` input gives an empty graph.

| Call | Result |
|---|---|
| `Has(id)` | whether `id` was a key of the input map (a component that only appears inside another's dependency list is **not** known) |
| `DependenciesOf(known id)` | a fresh copy of its list, same order, duplicates kept; **non-nil empty** slice when it has none |
| `DependenciesOf(unknown id)` | `nil` |

Changing a returned slice never changes the graph.

### 3.2 `MVPGraph()`

Returns a new graph each call with exactly these components:

| Component | Depends on |
|---|---|
| `engram` | nothing |
| `sdd` | `engram` |
| `skills` | nothing |
| `persona` | nothing |
| `permissions` | nothing |

`gga` and `context7` are not in it. `skills` deliberately does not depend on
`sdd`.

### 3.3 `SoftOrderingConstraints()`

Returns, in this order, the pairs `(persona, engram)` and `(persona, sdd)`.
A pair `(first, second)` means: when both are in a plan, `first` is installed
before `second`; neither pulls the other in. Reason: persona writes the base
prompt file that engram and sdd append to.

### 3.4 `TopologicalSort(dependencies)`

Input: component → list of components it requires. The node set is every key
plus every ID mentioned in any list. Output: all nodes, each once, every node
after all of its requirements. Among the nodes whose requirements are all
already placed, the **lexicographically smallest ID (byte order) is always
placed next**; this makes the result independent of map iteration order.

| Input | Output |
|---|---|
| `nil` or empty | non-nil empty slice, nil error |
| `{c, a, b}` no deps | `a, b, c` |
| `{b: [a]}` | `a, b` (`a` is a node though not a key) |
| `{a: [b], b: [c]}` | `c, b, a` |
| `{z, m, a: [z]}` | `m, z, a` |
| `{top: [l, r], l: [base], r: [base]}` | `base, l, r, top` |
| `{b: [a, a]}` | `a, b` (a repeated entry is harmless) |
| `{skills: [sdd], sdd: [engram], engram, persona}` | `engram, persona, sdd, skills` |
| `{a: [a]}`, `{a: [b], b: [a]}`, or any graph containing a cycle | `nil`, error |

The cycle error wraps `ErrDependencyCycle` (`errors.Is` holds) and its text
is exactly `dependency cycle detected: unresolved graph`. No partial order is
returned. The input map and its slices are not modified.

### 3.5 `applySoftOrdering(ordered, pairs)` (unexported, tested)

Returns a new slice; the input is never modified. Pairs are processed in the
order given. For each `(first, second)`: if both occur in the current result
and `first` is positioned after `second`, `first` is removed from its place
and reinserted immediately before `second`; everything else keeps its
relative order. If either is absent or the order is already right, nothing
changes. It never adds or removes elements.

| ordered | pairs | result |
|---|---|---|
| `engram, persona, sdd` | `(persona, engram)` | `persona, engram, sdd` |
| `engram` | `(persona, engram)` | `engram` |
| `persona` / `sdd` | `(persona, engram)` | unchanged |
| `persona, engram` | `(persona, engram)` | unchanged |
| `engram, persona, sdd, skills` | both built-in pairs | `persona, engram, sdd, skills` |

It does not re-check hard dependencies after moving, so it is only correct
when every `first` has no requirements of its own (true for `persona`).

### 3.6 `Resolver.Resolve(selection)`

`NewResolver(graph)` returns a resolver bound to that graph; it is stateless
and reusable. `Resolve` reads only `selection.Components` and
`selection.Agents` and does not modify the selection.

Steps:

1. Walk `selection.Components` in order. A component the graph does not know
   → error `unknown component "<id>"` (`%q`). Otherwise collect it and,
   depth-first in dependency-list order, everything it requires
   transitively. A requirement the graph does not know → error
   `component "<owner>" depends on unknown dependency "<dep>"`, where owner
   is the component whose own list names it. The first problem met in this
   walk is the one reported (so an earlier selection's broken dependency is
   reported before a later unknown selection).
2. Order the collected set with 3.4. A cycle → the 3.4 error unchanged.
3. Apply the built-in soft pairs (3.3) with 3.5.
4. `OrderedComponents` = that order: every selected or required component
   once; duplicates in the selection collapse. **Non-nil empty** when nothing
   was selected.
5. `AddedDependencies` = the components of `OrderedComponents` that were not
   in the selection, in plan order; **nil** when there are none.
6. Agents: each entry of `selection.Agents`, in order and with duplicates
   kept, goes to `Agents` if `catalog.IsSupportedAgent` accepts it, else to
   `UnsupportedAgents`. Each list is **nil** when it receives nothing.
7. `PlatformDecision` is left at its zero value; callers set it afterwards.

On any error the returned plan is the zero `ResolvedPlan`.

With the built-in graph (selection order never matters):

| Selected | `OrderedComponents` | `AddedDependencies` |
|---|---|---|
| none | `[]` (non-nil) | nil |
| `skills` | `skills` | nil |
| `engram` | `engram` | nil |
| `permissions` | `permissions` | nil |
| `sdd` | `engram, sdd` | `engram` |
| `skills, sdd` | `engram, sdd, skills` | `engram` |
| `persona, sdd` | `persona, engram, sdd` | `engram` |
| `persona, engram` | `persona, engram` | nil |
| `persona, permissions` | `permissions, persona` | nil |
| `persona, skills` | `persona, skills` | nil |
| `sdd, persona, permissions` | `persona, engram, permissions, sdd` | `engram` |
| all five | `persona, engram, permissions, sdd, skills` | nil |
| `sdd, sdd, engram, sdd` | `engram, sdd` | nil |
| `engram, gga` | error `unknown component "gga"` | |

Other graphs (observed):

| Graph | Selected | Result |
|---|---|---|
| `app: [lib, util]`, `lib: [base]`, `util: [base]`, `base`, `solo` | `app, solo` | order `base, lib, solo, util, app`; added `base, lib, util` |
| `engram, sdd, persona, aaa, zzz`, no deps | all | `aaa, persona, engram, sdd, zzz` (soft pairs apply to any graph containing those IDs) |
| `a: [b]` | `a` | `component "a" depends on unknown dependency "b"` |
| `a: [b]`, `b: [c]` | `a` | `component "b" depends on unknown dependency "c"` |
| `a: [b]`, `b: [a]` | `a` | `dependency cycle detected: unresolved graph` |
| zero `Graph` | `engram` | `unknown component "engram"` |

Agents example: `["nope", "claude-code", "", "claude-code", "nope"]` →
`Agents = [claude-code, claude-code]`, `UnsupportedAgents = [nope, "", nope]`.

### 3.7 `BuildReviewPayload(selection, resolved)`

Pure field mapping; nothing is validated or re-resolved.

| Payload field | Source |
|---|---|
| `Agents`, `UnsupportedAgents`, `AddedDependencies`, `PlatformDecision` | `resolved`, same slices (not copied) |
| `Persona`, `Preset`, `Skills`, `StrictTDD` | `selection`, same values |
| `Components` | one entry per `resolved.OrderedComponents`, same order; `Action` is `"auto-dependency"` when the ID occurs in `resolved.AddedDependencies`, otherwise `"selected"`; **non-nil empty** for an empty plan |
| `HasSDD` | true when `sdd` occurs in `resolved.OrderedComponents` |

`selection.Components` and `selection.Agents` are ignored. IDs in
`AddedDependencies` that are not in the plan are passed through but produce
no component entry. A zero selection and zero plan give the zero payload
except for the non-nil empty `Components`.

### 3.8 `PlatformDecisionFromProfile(profile)`

Copies `profile.OS` and `profile.Supported`; all other profile fields are
ignored. No validation of the OS string.

## 4. Data formats

None read or written. The two action strings and the error texts in section
3 are the only observable strings. Example payload for selection
`{Components: [persona, sdd], Persona: p, StrictTDD: true}` on the built-in
graph:

```text
ReviewPayload{
  Persona: p, StrictTDD: true, HasSDD: true,
  Components: [{persona selected} {engram auto-dependency} {sdd selected}],
  AddedDependencies: [engram],
}
```

## 5. Test inventory

All existing tests are `package planner`.

- `order_test.go`: one topological order; `applySoftOrdering` reorder,
  absent first/second/both, already ordered, input not mutated, both
  built-in pairs on a full list; cycle detected with `errors.Is`.
- `resolver_test.go`: skills alone; sdd pulls engram; skills+sdd order;
  persona before engram and sdd; engram-only and sdd-only do not pull
  persona; persona+engram; unsupported agents separated.
- `review_test.go`: platform decision carried into the payload and derived
  from profiles; skills, strict TDD and `HasSDD` mapping; resolver leaves
  `PlatformDecision` zero.
- `planner_contract_test.go` (`package planner_test`, added with this spec,
  17 tests): graph snapshot/copy semantics and zero graph; exact built-in
  graph; soft pairs; topological order table with repeat runs; cycle error
  text and nil result; input not modified; built-in resolution table
  including nil/non-nil shapes; custom graphs; all error texts and zero plan
  on error; agent partition with duplicates; payload mapping, empty plan,
  ignored selection fields; profile copy.

File placement: no file of this package is in `.deadcode-baseline.txt` and no
test names a source file. `scripts/deadcode-ratchet.sh` fails on new
unreachable functions: `TopologicalSort`, `SoftOrderingConstraints`,
`NewGraph`, `Graph.Has` and `Graph.DependenciesOf` are reachable today only
through `MVPGraph`/`Resolve`, so the new resolver must keep calling them (or
the ratchet will flag them).

Untestable today: nothing needs a missing seam. Agent support is decided by
`internal/catalog`, which currently accepts only `claude-code`; the tests use
that ID and obviously invalid ones.

## 6. Improvement notes

- `SoftOrderingConstraints` hands out shared package storage; a caller that
  writes into the result would change planning for the whole process. Goal:
  return data a caller cannot use to alter later results.
- The soft reorder can break a hard dependency if a pair's `first` ever gets
  requirements. Goal: either fold soft pairs into the ordering as extra
  edges limited to the components present, or verify the order afterwards;
  the tables in 3.6 must stay identical.
- The ordering re-sorts its ready list after every insertion and re-sorts
  child lists; a priority structure or a single sorted insert does the same
  work with less repetition. Graphs here have five nodes, so clarity matters
  more than speed.
- A cycle error does not say which components are involved. Goal: name
  them, keeping the `errors.Is` identity; the exact text is pinned by the
  contract test, so changing it requires updating that test deliberately.
- `Resolve` copies each dependency list through `DependenciesOf` once per
  component; fine, but avoid copying more than once.
- `BuildReviewPayload` shares slices with its inputs. No caller mutates
  them today; do not start copying without a reason, but do not rely on
  aliasing either.
- `Has` is false for a component that appears only as someone's dependency,
  which is what produces the "depends on unknown dependency" error. Keep
  that rule; it is the graph's only validation.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/planner/order_test.go` | deleted; covered by `internal/planner/planner_contract_test.go` |
| `internal/planner/resolver_test.go` | deleted; covered by `internal/planner/planner_contract_test.go` |
| `internal/planner/review_test.go` | deleted; covered by `internal/planner/planner_contract_test.go` |
| `internal/tui/screens/review_test.go` | deleted; covered by `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
