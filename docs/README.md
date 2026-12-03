# Delivery workflow

Every feature moves through four stages, plus a code-review step. Each stage is owned by a dedicated agent and leaves **one document** in `docs/features/<ID>/`. There are **two human approval gates**, after requirements and after architecture. The other gates are enforced by tooling.

```
 product-manager ──▶ backlog item
                          │
                          ▼
 [1] Requirements ──G1──▶ [2] Architecture ──G2──▶ [3] Development ──G3──▶ [3b] Review ──▶ [4] QA ──G4──▶ Pull request
 business-analyst         tech-architect           developer               code-reviewer     qa-engineer
 requirements.md          architecture.md          implementation.md       review.md         qa-report.md
                          (+ spec-review*)              ▲                      │                 │
                                                        └── changes requested ─┴── defects ──────┘
```
\* `spec-review` hardening is optional. It runs by default for payments, orders or stock, auth and personal data.

| Gate | Passes when | Decided by |
|---|---|---|
| **G1** | `requirements.md` has `status: approved`, every AC is testable, and no open question blocks design | Product owner (human) |
| **G2** | `architecture.md` has `status: approved`, every AC maps to a test, and the tasks are broken down | Tech lead (human) |
| **G3** | `scripts/verify.sh` is green, every task T-n is done, and `review.md` is `approved` | Automated + code-reviewer |
| **G4** | `qa-report.md` has `status: passed` | QA agent + CI |

## Using it with Claude Code

| Command | What it does |
|---|---|
| `/feature <idea>` | Creates a new feature (`F-NNN-slug`) and runs the requirements stage |
| `/feature F-001` | Reads the feature's status and runs the **next stage**, stopping at approval gates |
| `/feature F-001 approve` | Approves the document at the current gate and continues |
| `/requirements`, `/architecture`, `/develop`, `/review`, `/qa` | Runs a single stage directly |

A full loop looks like this:
1. `/feature Shopping cart: add/remove/update quantities, persisted for signed-in customers`
2. Read `docs/features/F-00X-shopping-cart/requirements.md`, answer the open questions, then approve.
3. `/feature F-00X`: the architect writes the design. Review it and approve.
4. `/feature F-00X`: the developer implements the tasks test-first, and `scripts/verify.sh` must be green.
5. `/feature F-00X`: the code reviewer checks the diff. When it requests changes, the feature goes back to the developer.
6. `/feature F-00X`: QA traces each AC to a test, adds edge-case tests, and gives a PASS/FAIL verdict. On FAIL the feature goes back to the developer.
7. Open a pull request using `.github/pull_request_template.md`.

## Where things live

| Path | Contents |
|---|---|
| `docs/product/` | Product vision, epic backlog, glossary |
| `docs/architecture/` | Architecture overview and ADRs |
| `docs/features/<ID>/` | The four stage documents of each feature |
| `docs/templates/` | Source templates for every stage |

## Agents and skills

| Agent (`.claude/agents/`) | Role | Skills it loads |
|---|---|---|
| `product-manager` | Vision, backlog, prioritisation, sprints (`docs/product/`) | product-brainstorming, sprint-planning, write-spec |
| `business-analyst` | Stage 1: requirements | requirements, write-spec, product-brainstorming |
| `tech-architect` | Stage 2: technical design and ADRs | architecture, system-design, adr, Laravel Go skills |
| `developer` | Stage 3: implementation, test-first | develop, debug, Laravel Go skills |
| `code-reviewer` | Stage 3b: diff review | review, Laravel Go skills |
| `qa-engineer` | Stage 4: verification | qa, testing-strategy, testing-laravel-go-apps |

- Process skills (ours): feature, requirements, architecture, develop, review, qa.
- Vendored skills (open source, see `.claude/third_party/README.md`): write-spec, product-brainstorming, sprint-planning, system-design, adr, testing-strategy, debug, goal-formatter, goal-spec, spec-review.
- Laravel Go framework skills (shipped with the skeleton): `.agents/skills/`, symlinked into `.claude/skills/`.
- Version-matched framework docs: run `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`.
