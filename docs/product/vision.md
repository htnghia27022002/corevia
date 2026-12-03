# Ecom — Product vision (draft)

> Initial draft. The product owner should refine this before the first feature runs.

## Goal
An online store where customers browse and buy products, and administrators manage the catalog and orders.

## Actors
- **Guest**: browses products and adds them to a cart.
- **Customer**: places orders and views order history.
- **Admin**: manages products, stock and orders.

## Epic backlog (proposed, not approved)
| Epic | Summary | Relevant Laravel Go capabilities |
|---|---|---|
| E1 Catalog | Categories, products, variants, search | models, search, pagination, filesystem (images) |
| E2 Cart | Guest and customer carts, merge on sign-in | session, models |
| E3 Checkout & Orders | Place orders, reserve stock, order status | transactions, durable workflows |
| E4 Payments | Payment gateway integration, webhooks | http-client, queues, idempotency |
| E5 Notifications | Order confirmation and shipping email/SMS | mail, notifications, queues |
| E6 Admin | Manage catalog, orders, customers | auth, authorization (policies) |
| E7 Real-time | Live order status updates | broadcasting, Inertia live props |

## Glossary
| Term | Meaning |
|---|---|
| SKU | Identifier of a single sellable product variant |
| Order | A placed purchase. Prices are locked at the time the order is placed |
