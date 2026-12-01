---
name: refine-agents-md
description: Refine petshop's AGENTS.md (CLAUDE.md links to it) by removing content the code already shows and recording design intent the code can't show
---

Refine `AGENTS.md` so it holds only what an agent cannot learn by reading the repository.
`CLAUDE.md` is a symbolic link to `AGENTS.md`; edit `AGENTS.md` and leave the link alone.

## Read first
- `AGENTS.md`, then the code and config it talks about: `main.go`, `app/`, `web/`, `Makefile`, `.air.toml`, `go.mod`, `.tool-versions`, `.gitignore`.
- `git log --oneline -20` and the current conversation, for decisions and their reasons.

## Remove
- Anything the repository already states: file layout, package names, dependency versions, Make targets and their commands, flag names and defaults.
- Generic advice that holds for any project ("write clear code", "add tests").
- Statements the code contradicts. Check each claim against the files; do not keep a rule just because it was written before.
- References to files that do not exist. Tell the user which ones you found instead of deleting them silently, since a missing file can be a mistake.

## Keep or add
- Product requirements and constraints from the user (what the tool must do, what it must never do).
- Design decisions with their reason, when the reason is not visible in the code. For example: why a library was chosen or rejected, why something runs at build time and not at runtime, why a step happens in Go rather than in the browser or on RunPod.
- Rules that guard against mistakes the code does not prevent: credentials, paid requests, files that must not be committed, Datastar patching that replaces whole elements.
- Open decisions, stated as open, so nobody treats them as settled.

Add a decision only if the user stated it or it is clear from the conversation or commit messages. If you cannot tell why something was done, ask the user rather than inventing a reason.

## Move directory-specific rules
- Move a rule that only matters when working inside one directory (for example how to add a Carbon component in `web/`) from `AGENTS.md` to a `CLAUDE.md` in that directory, which Claude reads when it works there. Create the file if it does not exist.
- Keep project-wide rules in `AGENTS.md`, and apply the same Remove, Keep and Write rules to the directory files.

## Write
- One rule per bullet, in English, imperative or declarative.
- Put the reason in the same bullet when it is not obvious: "X, because Y."
- Keep the existing sections unless a section becomes empty; do not add headings for a single bullet.
- Prefer fewer, sharper bullets. Shorter is better when nothing an agent needs is lost.

## Finish
- Show the diff of `AGENTS.md` and of any directory `CLAUDE.md` you touched, and list, in a few lines, what you removed and why, what you added and where it came from, and any question you need the user to answer.
- Do not stage or commit.
