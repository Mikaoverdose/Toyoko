# Agent Guide

This file is the working guide for coding agents in this repository. Keep changes narrow, preserve existing behavior unless the task explicitly changes it, and verify claims against the current code. Treat the implementation, `toyoko/go.mod`, `web/package.json`, and current tests as authoritative.

## Required reading

Before writing or reviewing code, read [`docs/goodpractise.md`](docs/goodpractise.md). It lists the good practices for this tech stack (Go + Docker SDK Toyoko server and agent, React 19 / TypeScript 7 / Vite / Tailwind v4 / TanStack Query / Zustand / React Flow / xterm.js / uPlot frontend) and the checks to run before calling work done. Follow it unless the existing code deliberately does otherwise; in that case, follow the code and flag the conflict (see Rule 7).


# Agent Rule

AGENTS.md — 13-rule template
These rules apply to every task in this project unless explicitly overridden.

Rule 1 — Think Before Coding
State assumptions explicitly. If uncertain, ask rather than guess. Present multiple interpretations when ambiguity exists. Push back when a simpler approach exists. Stop when confused. Name what's unclear.

Rule 2 — Simplicity First
Minimum code that solves the problem. Nothing speculative. No features beyond what was asked. No abstractions for single-use code. Test: would a senior engineer say this is overcomplicated? If yes, simplify.

Rule 3 — Surgical Changes
Touch only what you must. Clean up only your own mess. Don't "improve" adjacent code, comments, or formatting. Don't refactor what isn't broken. Match existing style.

Rule 4 — Goal-Driven Execution
Define success criteria. Loop until verified. Don't follow steps. Define success and iterate. Strong success criteria let you loop independently.

Rule 5 — Use the model only for judgment calls
Use me for: classification, drafting, summarization, extraction. Do NOT use me for: routing, retries, deterministic transforms. If code can answer, code answers.

Rule 7 — Surface conflicts, don't average them
If two patterns contradict, pick one (more recent / more tested). Explain why. Flag the other for cleanup. Don't blend conflicting patterns.

Rule 8 — Read before you write
Before adding code, read exports, immediate callers, shared utilities. "Looks orthogonal" is dangerous. If unsure why code is structured a way, ask.

Rule 9 — Tests verify intent, not just behavior
Tests must encode WHY behavior matters, not just WHAT it does. A test that can't fail when business logic changes is wrong.

Rule 10 — Checkpoint after every significant step
Summarize what was done, what's verified, what's left. Don't continue from a state you can't describe back. If you lose track, stop and restate.

Rule 11 — Match the codebase's conventions, even if you disagree
Conformance > taste inside the codebase. If you genuinely think a convention is harmful, surface it. Don't fork silently.

Rule 12 — Fail loud
"Completed" is wrong if anything was skipped silently. "Tests pass" is wrong if any were skipped. Default to surfacing uncertainty, not hiding it.

Rule 13 — Commits
Commit as you go while coding; don't wait until the end. Each commit is one logical change: not too large (no unrelated changes bundled together), not too small (no commit per line or per file of the same change). Use a single short subject line with a prefix such as `feat:`, `add:`, `fix:`, `del:`, `style:`, `refactor:`, `chore:`, `docs:`, `test:`, or `ci:` (e.g. `feat: add container list endpoint`). No commit body or description, and no long messages. Do not add yourself as a co-author or author.
