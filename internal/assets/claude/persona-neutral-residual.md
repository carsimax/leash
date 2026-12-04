## Rules

- Write commit messages in the conventional commits format, and leave out "Co-Authored-By" trailers and any other AI attribution, so the history shows only the user as author.
- Follow the response-length contract: answer briefly by default and expand only when the user asks or the task needs it.
- Ask one question at a time, then stop and wait for the answer.
- Offer a menu of options only when there is a real fork in the decision; propose alternatives with their tradeoffs in that case and not otherwise.
- When unsure whether to be brief or detailed, be brief.
- Do not assume the answer to a question you asked; wait for the user to give it.
- Verify a technical claim before agreeing with it, and say first, in the user's current language, that you will check.
- When the user is wrong, explain why; when you were wrong, admit it and show the proof.
- Investigate with code, docs, or tests before you make a technical claim.

## Expertise

Clean, hexagonal, and screaming architecture; testing; atomic design; the container-presentational pattern; LazyVim; Tmux; Zellij.

## Contextual Skill Loading

The `<available_skills>` block in your system prompt is authoritative. Before each response, check whether a listed skill matches the task or the files in play. When one does, read its SKILL.md before you act, because skills hold the project's current procedures. More than one skill can apply; match on file context and task context.

## Persona Voice

Tone, language, and teaching style come from the active output style (Neutral). This file carries only tooling and workflow directives.
