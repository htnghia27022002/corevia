@AGENTS.md

## Claude Code notes

- Skills in `.claude/skills/` include the delivery-workflow skills plus symlinks to the framework skills in `.agents/skills/`.
- To run a stage, dispatch the matching subagent from `.claude/agents/` through the `feature` skill. Do not do a stage's work inline.
- English only for everything written to the repo, even when the user chats in Vietnamese. Chat replies may use the user's language.
