# PR review process

Defines what the `opencode-review` workflow
(`.github/workflows/opencode-review.yml`) checks on every pull request.
The review agent reads this file on each run, together with AGENTS.md
and GLOSSARY.md. Humans read it to know what evidence the reviewer
expects from a PR.

## What is reviewed

Reviewed: non-draft PRs by the repository owner, opened in this
repository. The workflow's `if` condition is the source of truth.

Not reviewed: drafts, forks, dependabot PRs, release-please PRs
(label `autorelease: pending`).

## Review axes

- **Spec**: does the diff implement what the ticket asked? Sources of
  truth, in order: the ticket the PR closes («Тикет»), its acceptance
  criteria mirrored in «Критерии приёмки», the deliberate decisions
  declared in «Как сделано». «Проверки» is evidence to verify —
  commands, results, SHA, CI and browser-artifact links — not scope.
  «Заметки для ревьюера» are the author's pointers, not obligations.
- **Standards**: the repo rules in AGENTS.md (generated files, API
  contract pipeline, lint exceptions, Conventional Commits, secrets)
  and the domain terms and invariants in GLOSSARY.md (non-overlapping
  appointments, the 14-day booking window, slot tiling from
  OWNER_WORK_START to OWNER_WORK_END).

## Approval evidence

An implementation PR must rest on a scope agreed by a human. Any of
these counts:

1. A comment from OWNER/MEMBER/COLLABORATOR in the linked ticket that
   approves the ticket, its acceptance criteria, or a scope correction
   the PR then follows.
2. The linked ticket is labeled `ready-for-agent` or `ready-for-human`
   (docs/agents/triage-labels.md) — triaged as fully specified.

Missing evidence is reported as a process finding («нет подтверждённого
согласования»), not as a code defect.

## Scope agreement

The agreed scope = the ticket's acceptance criteria + the deliberate
decisions declared in «Как сделано» + the rollback plan declared in
«Способ отката».

The reviewer reports «изменения вне согласованного скоупа» when the
diff goes beyond it: drive-by refactoring, edits under `.github/` or
opencode config, dependency bumps, suppressed lint or security rules
(AGENTS.md requires a written reason and a human decision for those
anyway), or domain behavior changes that no acceptance criterion covers.

## Findings

Each finding names: file, line, the failure conditions (the input or
sequence that triggers it) and the impact (whom it affects — Гость or
Владелец — and how). What cannot be confirmed from the diff and the
ticket is a question, not a defect, and is marked as such. When nothing
is confirmed, the review says so explicitly; no invented findings.

## Re-reviews

On new pushes the reviewer checks the new changes and the behavior they
can affect, and does not repeat resolved findings unless new evidence
reopens them. Earlier reviews are the PR comments that carry the marker
`<!-- opencode-review -->`.

## Output

One comment per run. The workflow prepends an AI disclaimer, the marker
`<!-- opencode-review -->` and the heading `## Ревью PR (opencode)`;
the body must not repeat them. In Russian, Markdown:

- Вердикт: нет подтверждённых дефектов | дефектов: N, вопросов: M
- Соответствие спеке: … (по «Критериям приёмки» тикета #N)
- Согласование с человеком: есть / нет — основание
- Скоуп: в рамках / вне рамок — что именно
- Дефекты: `файл:строка` — условие — влияние
- Вопросы: …
