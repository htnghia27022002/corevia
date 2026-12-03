# ADR-0003: English-only repository content

- Status: accepted
- Date: 2026-12-03

## Context
The code base is shared by people and AI agents, and the framework's docs, skills and APIs are all in English. Mixing languages makes code search, naming and review inconsistent.

## Decision
Everything committed to the repository is written in English:
- source code and identifiers;
- comments;
- documentation, feature docs and ADRs;
- commit messages, branch names, PR titles and descriptions;
- test names and log messages.

User-facing UI strings shown to shoppers are product content. They follow the product's localization decision, but they live in translation files keyed by English identifiers.

## Consequences
- Positive: consistent naming, better tooling and agent accuracy.
- Negative: non-English speakers write docs in a second language. Conversations with the team may still happen in any language.
