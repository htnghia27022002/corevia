# Third-party skills

These skills are vendored into `.claude/skills/` from open-source plugins. Their license texts are in this folder.

| Skill | Source | Commit | License | Changes |
|---|---|---|---|---|
| write-spec, product-brainstorming, sprint-planning | [anthropics/knowledge-work-plugins](https://github.com/anthropics/knowledge-work-plugins) `product-management/skills/` | `7c79abd1e3d642ae1c56c128d65c9e818d121c33` | Apache-2.0 | Removed the CONNECTORS.md pointer line |
| system-design, testing-strategy, debug | same repo, `engineering/skills/` | `7c79abd1e3d642ae1c56c128d65c9e818d121c33` | Apache-2.0 | Removed the CONNECTORS.md pointer line |
| adr | same repo, `engineering/skills/architecture` | `7c79abd1e3d642ae1c56c128d65c9e818d121c33` | Apache-2.0 | Renamed from `architecture` to `adr`, added the repo's ADR location |
| goal-formatter, goal-spec, spec-review | [jgsystemsconsulting/jgs-goal-spec](https://github.com/jgsystemsconsulting/jgs-goal-spec) `skills/` | `a14b3c8f685b3456ddb076e13aacecdda69bf921` | MIT (c) 2026 JG Systems Consulting Ltd. | None |
| review (project skill) | Adapted from [anthropics/claude-plugins-official](https://github.com/anthropics/claude-plugins-official) `plugins/code-review` and knowledge-work-plugins `engineering/skills/code-review` | `e599fbcef8b361848e833ec5e3f5de10f450dac7` | Apache-2.0 | Rewritten for local diffs and this repo's workflow |

To update a vendored skill, re-copy it from the source commit you want, re-apply the changes listed above, and update the commit hash here.
