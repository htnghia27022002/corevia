# Product backlog

Owned by the `product-manager` agent.

**Status: not yet derived.** The backlog will be derived from `feature-catalog.md` once the product owner has marked its Decision column. Until then, the catalogue is the single source of candidate features, priorities, dependencies and open questions. Do not start `/feature` runs from this file before that approval.

When the backlog is derived, each row will reference a catalogue ID. Its `F-NNN` feature ID is added when `/feature` creates the folder.

## Proposed MVP delivery order (pending approval)

This is the MVP from `feature-catalog.md` in dependency order, grouped into milestones that each end with a demo.

| # | Catalogue ID | Feature | Milestone |
|---|---|---|---|
| 1 | ADM-01 | Back-office access | M1 Platform foundation |
| 2 | PLT-02 | Store settings | M1 |
| 3 | PLT-01 | Module toggles (early, so that every later feature registers with a module) | M1 |
| 4 | PLT-05 | Storefront localisation | M1 |
| 5 | PLT-03 | Branding basics | M1 |
| 6 | CAT-01 | Product management | M2 Catalogue, stock and content |
| 7 | CAT-02 | Category management | M2 |
| 8 | CAT-03 | Product images | M2 |
| 9 | PLT-15 | Product type and fulfilment framework | M2 |
| 10 | PLT-16 | Physical product type | M2 |
| 11 | INV-01 | Stock levels | M2 |
| 12 | INV-02 | Stock adjustments and movement history | M2 |
| 13 | CMS-01 | Static content pages | M2 |
| 14 | CMS-03 | Navigation menus | M2 |
| 15 | LRN-01 | Course builder | M2 |
| 16 | LRN-02 | Text and file lessons | M2 |
| 17 | LRN-03 | Video lessons (blocked by Q21) | M2 |
| 18 | ASM-01 | Question bank (objective types) | M2 |
| 19 | ASM-06 | Quiz and exam builder | M2 |
| 20 | ASM-07 | Quizzes in courses | M2 |
| 21 | CUS-01 | Customer accounts | M3 Buy |
| 22 | SF-02 | Category and product listing | M3 |
| 23 | SF-03 | Product detail page | M3 |
| 24 | SF-01 | Home page | M3 |
| 25 | SF-04 | Shopping cart | M3 |
| 26 | SHP-01 | Flat shipping fee | M3 |
| 27 | INV-03 | Stock reservation with expiry | M3 |
| 28 | SF-05 | Checkout and order placement | M3 |
| 29 | PAY-01 | Payment records and status | M3 |
| 30 | PLT-09 | Payment method configuration (blocked by Q3) | M3 |
| 31 | PAY-02 | Online payment gateway (blocked by Q3) | M3 |
| 32 | ORD-01 | Back-office order list and detail | M4 Fulfil and learn |
| 33 | ORD-02 | Order and line status workflow | M4 |
| 34 | ORD-03 | My orders | M4 |
| 35 | LRN-05 | Course purchase and enrollment | M4 |
| 36 | ADM-04 | Order confirmation and access email | M4 |
| 37 | LRN-06 | My courses and course player | M4 |
| 38 | ASM-08 | Attempts and auto-grading | M4 |
| 39 | PLT-12 | Seed and demo data packs | M4 |

Items with no dependency on each other can run in parallel, for example the content features (13–20) alongside the stock features (11–12), and ORD-03 alongside LRN-05.
