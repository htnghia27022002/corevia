---
name: feature
description: Orchestrates the Corevia delivery workflow (requirements → architecture → development → review → QA) for one feature. Use when the user runs /feature, asks to start a new feature, or asks to continue or advance a feature (e.g. "continue F-002", "next stage", in any language). Creates the feature folder, detects the current stage from the docs' status fields, dispatches the right role subagent, and stops at human approval gates.
argument-hint: "<feature idea> | F-NNN [approve]"
---

# Feature pipeline orchestrator

The workflow is defined in `docs/README.md`. Each stage is done by a role subagent from `.claude/agents/`, launched with the Agent tool (`subagent_type` = the agent name). You orchestrate: you do not do a stage's work yourself.

## 1. Resolve the feature

- **Argument is an idea (free text)**: create a new feature.
  1. Find the next number from the `docs/features/F-*` folders. Start at `F-001`.
  2. Make a short kebab-case English slug, for example `F-003-shopping-cart`.
  3. Create `docs/features/<ID>/`.
  4. Add a row to the table in `docs/features/README.md`.
- **Argument is an ID (`F-003` or a full folder name)**: open that folder.
- **No argument**: list the features with their stages, and ask which one to continue.

## 2. Detect the stage

Read the frontmatter `status:` of each doc in `docs/features/<ID>/`:

| State of docs | Next action |
|---|---|
| no `requirements.md` | Stage 1. Run `business-analyst` |
| `requirements.md` is `draft` | **Gate G1**. Show the open questions and a summary, and ask the user to answer them or approve |
| requirements `approved`, no `architecture.md` | Stage 2. Run `tech-architect` |
| `architecture.md` is `draft` | **Gate G2**. Summarise the design and risks, and ask the user to approve or request changes |
| architecture `approved`, `implementation.md` missing or `in-progress` | Stage 3. Run `developer` |
| implementation `done`, `review.md` missing or `pending` | Stage 3b. Run `code-reviewer` |
| review `changes-requested` | Run `developer` with the critical and major findings, then run `code-reviewer` again |
| review `approved`, `qa-report.md` missing or `pending` | Stage 4. Run `qa-engineer` |
| qa-report `failed` | Run `developer` with the bug list from `qa-report.md`, then run `code-reviewer` and `qa-engineer` again |
| qa-report `passed` | Done. Propose a commit and a PR using `.github/pull_request_template.md` |

**Approvals**: only the user approves. When the user says to approve (for example "approve", or `/feature F-003 approve`, in any language), set `status: approved` and today's `updated:` in the doc at the current gate. Then continue to the next stage in the same turn.

If the user gives feedback at a gate, re-run the same stage's agent with that feedback. Keep the status `draft`.

### Optional: spec hardening before G2

After `tech-architect` returns, decide whether to harden the design with the `spec-review` skill. Run it yourself, in this session: it spawns reviewer subagents, and subagents cannot spawn agents. Run it when either is true:
- the user asks for it;
- the feature touches payments, orders or stock, authentication, or personal data.

Point it at `architecture.md`, with `requirements.md` as context, and map its 8-section vocabulary onto our template. Keep its triage log next to the doc (`architecture-spec-review-log.md`). Skip its `/goal` exit artifact, because the next stage is our developer agent. Present the converged result at G2.

### Upstream: product work

Requests about the vision, the backlog, prioritisation or sprint planning are not features. Dispatch the `product-manager` agent for those. Its backlog items become `/feature <item>` calls.

## 3. Dispatch a stage

Give the subagent a self-contained prompt. It starts cold, so include:
- the feature ID and folder path,
- the stage's input docs to read,
- any user feedback or answers given in this conversation,
- for a fix loop: the failing ACs and bug IDs.

Run stages in the foreground, one at a time. After each agent returns:
1. Read the doc it produced, and check that the frontmatter status is valid.
2. Update the stage column in `docs/features/README.md`.
3. Tell the user briefly, in the language they are chatting in, what was produced, what needs their decision, and what the next command is.

## 4. Guardrails

- Never skip a human gate (G1, G2), even if the user seems in a hurry. Ask for an explicit approval.
- Do not run two stages of the same feature in parallel. Separate features can run in parallel when the user asks.
- For a tiny change (a copy edit or a one-line bug fix), skip straight to the `developer`. G3 (`scripts/verify.sh`) still applies.
- Do not commit, push or open a PR unless the user asks.
