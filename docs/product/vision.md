# Ecom — Product vision (draft)

> Draft. The product owner still has to approve it. The full list of candidate features is in `feature-catalog.md`, which is also waiting for approval.

## Goal
Ecom is a **reusable, configurable commerce platform** that can be set up quickly for each new client. A client store can sell physical goods, digital downloads, online courses and tests/exams. Shoppers buy through one storefront and one checkout. A back office runs content, catalogue, learning, assessment, orders, customers, payments, inventory and shipping. Each client deployment switches modules on or off: for example, a client that only sells courses turns Warehouse and Shipping off.

## Actors

### Storefront
- **Guest**: browses products and courses, previews free lessons, and fills a cart.
- **Customer**: has an account, places orders, and sees order history. Called a **learner** when enrolled in a course or entitled to test attempts.

### Back office
- **Platform operator**: our team. Sets up client deployments (modules, branding, providers, demo data) and creates the first store admin.
- **Store admin**: the client's administrator, with full access to their store. Manages settings, staff and everything below.
- **Content editor**: CMS pages, banners, menus, blog and SEO content.
- **Order/support staff**: orders, returns, customer enquiries and manual enrollments.
- **Warehouse staff**: stock, receiving, transfers, picking, packing and shipping.
- **Accountant**: payments, refunds, reconciliation, tax and invoices.
- **Instructor**: authors and teaches courses, answers learner questions, and grades essays.

The MVP has only the platform operator, store admins, guests and customers. The other roles come with roles and permissions in R2 (see `feature-catalog.md`, PLT-07).

## Domains (proposed, not approved)
These domains replace the earlier epic list (E1–E7). The former E7 "Real-time" is in the catalogue's parking lot.

| Domain | Prefix | Summary | Relevant Laravel Go capabilities |
|---|---|---|---|
| Platform & Configuration | PLT | Module toggles, store settings, branding, localisation, roles, provider registry, product types and fulfilment, demo data, onboarding | config, auth policies, service wiring |
| Storefront | SF | Customer-facing browsing, cart and checkout | Inertia pages, session |
| CMS | CMS | Pages, banners, menus, blog and SEO content | models, filesystem |
| Catalog | CAT | Products, categories, variants, media, pricing and reviews | models, search, pagination, filesystem |
| Learning (LMS) | LRN | Courses, lessons, enrollment, access rules, progress and certificates | models, queues, filesystem |
| Assessment | ASM | Question bank, quizzes and exams, attempts, grading and results | models, transactions, scheduled tasks |
| Orders | ORD | Order lifecycle, line fulfilment and returns | transactions, durable workflows |
| Customers | CUS | Accounts, addresses, segments and support | auth, models |
| Payments | PAY | Gateways, COD, refunds, reconciliation, tax and e-invoices | http-client, queues, idempotency |
| Warehouse / Inventory | INV | Warehouses, stock levels and movements, receiving, transfers, picking and packing | transactions, models |
| Shipping | SHP | Fees, carriers and tracking | http-client, queues |
| Promotions | PRM | Coupons, automatic promotions and loyalty | models, transactions |
| Reporting | RPT | Dashboards and reports | queries, queues (exports) |
| Administration | ADM | Back-office access, staff, notifications, audit and compliance | auth, mail, notifications |
| Integrations | INT | Analytics, marketplaces, accounting and public API | http-client, queues |

## Glossary
| Term | Meaning |
|---|---|
| Platform operator | Our team, in its role of setting up and configuring client deployments |
| Client deployment | One configured instance of the platform for one client. Tenancy (one deployment per client, or a shared deployment) is an open decision; single-tenant is recommended |
| Module | A domain capability (for example Learning, Warehouse or Shipping) that can be switched on or off per deployment |
| Storefront | The customer-facing website of a client store |
| Back office | The staff-facing administration area of a client store |
| Product | Anything sellable. Every product has exactly one product type |
| Product type | The kind of product (physical, digital download, course, test/exam, bundle, subscription). The type decides shipping, stock, account requirements and fulfilment |
| Fulfilment | What happens to an order line after payment: a shipment for physical items, a download link for digital items, an enrollment for courses, attempts for tests |
| SKU | Identifier of a single sellable unit. A simple product has one SKU, and a product with variants has one SKU per variant |
| Variant | One combination of options (for example size M, red) of a physical product, with its own SKU, price and stock |
| Cart | The list of products a shopper intends to buy. It can mix product types |
| Order | A placed purchase. Prices are locked at the time the order is placed |
| Order line | One product in an order, with its own fulfilment status |
| Minor units | Money is stored as an integer in the currency's smallest unit (VND has no subunit in practice) |
| Payment | One attempt to collect money for an order, through a provider (gateway, COD or bank transfer) |
| COD | Cash on delivery: the carrier collects payment when the parcel is delivered |
| Refund | Money returned to the customer, in full or in part, through the gateway or recorded manually |
| E-invoice | A VAT invoice issued electronically through an authorised provider |
| Warehouse | A stock location. The MVP has one default warehouse |
| Stock on hand / reserved / available | Units physically held / held for unpaid orders / available to sell (on hand minus reserved) |
| Stock movement | A recorded change of stock with a reason (receipt, sale, reservation, release, adjustment, transfer, return) |
| Shipment | A parcel sent to the customer for the physical lines of an order |
| RMA | Return merchandise authorisation: an approved customer return request |
| Course | A sellable learning product made of modules and lessons |
| Lesson | A unit of course content: video, text, file, live session or quiz |
| Enrollment | A learner's access to a course, created by a paid order or by staff, either lifetime or time-limited |
| Drip content | Lessons that unlock on a schedule rather than all at once |
| Learner | A customer who is enrolled in a course or entitled to test attempts |
| Question bank | Reusable questions organised by category, tag and difficulty |
| Quiz / exam | An assessment assembled from the question bank, with rules (time limit, attempts, pass mark, shuffling). It is embedded in a course or sold as a standalone test |
| Attempt | One sitting of a quiz or exam by a learner, timed on the server, with only one active attempt at a time |
| Pass mark | The minimum score needed to pass a quiz or exam |
| Certificate | A document issued on course completion or on passing an exam, with a public verification link |
| Coupon | A code that gives a discount under conditions |
| Release (MVP / R2 / R3+) | The proposed delivery wave of a catalogue feature |
