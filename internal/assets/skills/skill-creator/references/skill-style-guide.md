# LLM-first skill style guide

Read this when you create or audit a skill and the repo's `docs/skill-style-guide.md` is not available. It decides the structure, frontmatter, size and supporting files of a skill.

## Structure

Every skill has seven parts, in this order:

1. Frontmatter.
2. `## Activation Contract`: when the skill applies and when it does not.
3. `## Hard Rules`: the few rules that matter most, each with its scope.
4. `## Decision Gates`: a compact table or list that maps a situation to an action.
5. `## Execution Steps`: the procedure, numbered where order matters.
6. `## Output Contract`: what the skill returns.
7. `## References`: local files only.

A `## Compact Rules` section is not required; the registry indexes triggers, and the skill body is read in full when the skill loads.

## Frontmatter

- `name` equals the directory name.
- `description` is a single quoted line that begins with `Trigger:` followed by the words users or agents will say, then one sentence on what the skill does. Aim for 160 characters or fewer.
- Include `license` and `metadata` with `author` and `version`.
- Add no other keys beyond `user-invocable` and `disable-model-invocation`.

## Body size

Target 180 to 450 tokens. Recommended maximum 700. Hard maximum 1000. A longer explanation moves to `references/`.

## Do

- Write imperative sentences a model can follow literally.
- Give each absolute rule its scope and its reason.
- Put the activation condition and the two or three rules that matter at the top, because compaction keeps the top of a skill.
- Use tables for choices and checklists for multi-step flows.
- Say whether a supporting script is run or only read.
- Keep references one level deep from `SKILL.md`.

## Do not

- Add a `Keywords` section or repeat trigger words in the body.
- Write tutorials, history or background prose.
- Paste large templates into the body.
- Link to files that do not exist locally.
- Stack emphasis words to raise priority; state the rule once, plainly.

## Supporting files

| Content | Location |
|---|---|
| Templates, schemas, fixtures, generated examples | `assets/` |
| Concepts, edge cases, pointers to repo docs | `references/` |

A reference file longer than 100 lines opens with a contents list.

## Registry behavior

`lsh skill-registry refresh` indexes each skill's name, trigger text, scope and path. A delegating agent passes the exact skill paths to the child instead of pasting skill text. `skill-improver` audits skills against this guide.

## Quality gates

A skill passes when:

- the frontmatter lints (name, one-line quoted description with `Trigger:`, allowed keys);
- the body is within budget and in the section order above;
- every reference resolves to a local file;
- its description is distinct from the descriptions of neighboring skills.

## Refactor checklist

1. Fix the frontmatter first.
2. Convert tutorial prose into rules, tables or a reference file.
3. Trim the body to budget by moving detail out, without deleting it.
4. Expose branching that the prose hides as a decision table.
5. Report conflicts between skills; leave them for a human to resolve.
