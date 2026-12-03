# Delivery workflow

Every feature moves through four stages. Each stage is owned by a dedicated agent and leaves **one document** in `docs/features/<ID>/`. There are **two human approval gates**, after requirements and after architecture. The other gates are enforced by tooling.

```
 idea ──▶ [1] Requirements ──G1──▶ [2] Architecture ──G2──▶ [3] Development ──G3──▶ [4] QA ──G4──▶ Pull request
          requirements-analyst      tech-architect           developer               qa-engineer
          requirements.md           architecture.md          implementation.md       qa-report.md
                                                                  ▲                       │
                                                                  └──── defects (FAIL) ───┘
```

| Gate | Passes when | Decided by |
|---|---|---|
| **G1** | `requirements.md` has `status: approved`, every AC is testable, and no open question blocks design | Product owner (human) |
| **G2** | `architecture.md` has `status: approved`, every AC maps to a test, and the tasks are broken down | Tech lead (human) |
| **G3** | `scripts/verify.sh` is green and every task T-n is done | Automated |
| **G4** | `qa-report.md` has `status: passed` | QA agent + CI |

## Using it with Claude Code

| Command | What it does |
|---|---|
| `/feature <idea>` | Creates a new feature (`F-NNN-slug`) and runs the requirements stage |
| `/feature F-001` | Reads the feature's status and runs the **next stage**, stopping at approval gates |
| `/feature F-001 approve` | Approves the document at the current gate and continues |
| `/requirements`, `/architecture`, `/develop`, `/qa` | Runs a single stage directly |

A full loop looks like this:
1. `/feature Shopping cart: add/remove/update quantities, persisted for signed-in customers`
2. Read `docs/features/F-00X-shopping-cart/requirements.md`, answer the open questions, then approve.
3. `/feature F-00X`: the architect writes the design. Review it and approve.
4. `/feature F-00X`: the developer implements the tasks test-first, and `scripts/verify.sh` must be green.
5. `/feature F-00X`: QA traces each AC to a test, adds edge-case tests, and gives a PASS/FAIL verdict. On FAIL the feature goes back to the developer.
6. Open a pull request using `.github/pull_request_template.md`.

## Where things live

| Path | Contents |
|---|---|
| `docs/product/` | Product vision, epic backlog, glossary |
| `docs/architecture/` | Architecture overview and ADRs |
| `docs/features/<ID>/` | The four stage documents of each feature |
| `docs/templates/` | Source templates for every stage |

## Agents and skills

- Role agents: `.claude/agents/`. These are requirements-analyst, tech-architect, developer and qa-engineer.
- Process skills: `.claude/skills/` (feature, requirements, architecture, develop, qa).
- Laravel Go framework skills (shipped with the skeleton): `.agents/skills/`, symlinked into `.claude/skills/`.
- Version-matched framework docs: run `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`.
