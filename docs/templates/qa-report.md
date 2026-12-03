---
feature: F-XXX-slug
stage: qa
status: pending          # pending | passed | failed
owner: qa-engineer
updated: YYYY-MM-DD
---

# <F-XXX> — QA report

## 1. Verdict
**PASS / FAIL** — one-sentence reason.

## 2. Acceptance criteria traceability
| AC | Covering test | Result | Notes |
|---|---|---|---|
| AC-1.1 | `TestX` | ✅ / ❌ | |

## 3. Additional tests (written by QA)
| Test | Purpose (edge case, authorization, validation…) | Result |
|---|---|---|

## 4. Manual / browser checks
| Scenario | Result | Evidence (screenshot / log) |
|---|---|---|

## 5. Defects
| ID | Severity (blocker/major/minor) | Description & repro steps | Related AC | Status |
|---|---|---|---|---|

## 6. Quality gate
- [ ] `scripts/verify.sh` is green
- [ ] Every Must AC has a passing test
- [ ] No open blocker/major defects
