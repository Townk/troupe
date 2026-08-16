# ADR-0001: troupe supersedes ai-playbook ADR-0009's single-repo clause

**Status:** Accepted

**Date:** 2026-08-15

## Context and Problem Statement

ai-playbook's [ADR-0009](https://github.com/Townk/ai-playbook/blob/master/docs/architecture/adrs/0009-playbook-first-layering.md)
("Playbook-first layering: core schema + executor as `pkg/`, AI as a
plug-in layer") built the standalone interaction-toolkit binary, `ask`, and
was explicit about where it would live. Its Consequences section states:

> The `ask` binary ships from this repo (the `apb` pattern — a third
> GoReleaser build), NOT a separate repo: the standalone `ai-assist-input`
> binary was deliberately retired into this module at v0.6.0; this decision
> re-offers the standalone *surface* without re-fragmenting the codebase.

That reasoning was sound for the world it was written in: `ask` had exactly
one consumer (ai-playbook itself, plus the user's chezmoi shims calling the
binary), so a second module and its own release/versioning/CI machinery
would have been pure overhead for a surface only one project actually
exercised. Keeping the dialog toolkit inside ai-playbook, promoted to
`pkg/dialog`, was the least-fragmented path.

The question this ADR answers: does that single-repo reasoning still hold
now that the dialog/theme toolkit is not the only widget surface in play,
and it is not the only application that wants one?

## Decision Drivers

- The fact ADR-0009 relied on — one consumer, one caller language — no
  longer holds.
- A widget library that several applications depend on needs its own
  release cadence, versioning, and compatibility contract, independent of
  any one consumer's roadmap.
- The house pattern (logic stays in the caller; the widget renders and
  reflects) generalizes past dialogs — a dashboard widget (`jobs`) and a
  frame/timeline pair are the same shape of problem, and none of them are
  ai-playbook-specific.
- Avoid re-fragmenting for its own sake: the decision must still name what
  does *not* move (ADR-0009's own concern).

## Considered Options

- Keep growing `pkg/dialog` inside ai-playbook, and have every other
  consumer (Terminal Time Machine's scrub UI, the job runner) import
  `github.com/Townk/ai-playbook/pkg/dialog` directly.
- Extract a standalone `troupe` module: a Go library at its root
  (`troupe/dialog`, `troupe/theme`, `troupe/jobs`, …) and a single
  `troupe` binary exposing the same surfaces as subcommands.

## Decision Outcome

Chosen option: **standalone `troupe` module**, because the fact that made
ADR-0009's single-repo call correct has changed. The widget set now serves
at least three applications — ai-playbook, Terminal Time Machine's scrub
UI, and the job runner — and two languages of caller — Go programs
importing the packages directly, and zsh scripts driving the `troupe`
binary. A widget toolkit with three consumers and two caller languages is
a shared dependency, not an ai-playbook internal; leaving it inside
ai-playbook would force every non-ai-playbook consumer to depend on (and
version-lock against) an application repo that has no reason to track
their release needs.

troupe's charter (§1 of the design spec) keeps ADR-0009's shape at the
widget level — logic stays in the caller, the widget renders and reflects
— and simply moves the toolkit to the layer that shape implies once there
is more than one caller: its own module.

### Positive Consequences

- ai-playbook becomes a *dependent* of troupe rather than its host: it
  swaps `pkg/dialog` for the troupe module, deletes the four extracted
  directories, and keeps `ai-playbook input` as a thin private wrapper —
  its float plumbing (`--out-fifo`/`--in-fifo`/`--history`/`--thinking`)
  stays private to ai-playbook, per its own `ask` spec, and is not part of
  troupe's public surface.
- Terminal Time Machine's scrub UI and the job runner get a first-class
  dependency instead of reaching into an application repo's internals.
- troupe's engineering conventions (Apache-2.0, stdlib tests, golangci via
  the `tool` directive, `make check`, keepachangelog, Conventional
  Commits) are mirrored wholesale from ai-playbook, so the split costs no
  process divergence.

### Negative Consequences

- A second repo, module, and release/CI surface to maintain where before
  there was one — the overhead ADR-0009 was explicitly avoiding when it
  had only one consumer. Accepted because that overhead is now amortized
  across three consumers instead of paid for zero benefit.
- Migration is staged, not instant (spec §5): v0.1 extracts dialogs/theme
  and ships `troupe jobs`; `frame`/`timeline` fold in at v0.2; ai-playbook's
  own swap to the troupe dependency is a separate, unscheduled release on
  its own cadence.

## Pros and Cons of the Options

### Keep `pkg/dialog` inside ai-playbook

- Good, because it is the status quo — zero migration cost today.
- Bad, because it forces Terminal Time Machine and the job runner to
  depend on an application repo for a general-purpose widget toolkit,
  and couples the toolkit's release cadence to ai-playbook's.

### Standalone `troupe` module

- Good, because it matches the toolkit to its actual consumer shape: three
  applications, two caller languages, no single owner among them.
- Good, because ADR-0009's own layering principle (replaceable pieces,
  narrow interfaces) is what motivates pulling the toolkit out once it has
  more than one dependent.
- Bad, because it is a second repo to keep in sync engineering-convention
  -wise with ai-playbook (mitigated: this ADR and the v0.1 scaffold mirror
  those conventions exactly, not by reinvention).

`ai-assist-input` and `ai-assist-pager` are ai-playbook's ancestors and are
NOT folded into troupe — nothing is taken from them; they predate the
`pkg/dialog` promotion this ADR now moves out.
