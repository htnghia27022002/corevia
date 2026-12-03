# Product backlog

Owned by the `product-manager` agent. Each item is a feature candidate, sized for one pass of the delivery workflow (requirements → architecture → development → review → QA). Start one with `/feature <item>`. When a feature folder is created, write its `F-NNN` ID in the "Feature ID" column.

- **Status**: draft. Derived from the draft vision in `vision.md`. The product owner has not approved the epics or this backlog yet.
- **Ordering**: items are listed in dependency order inside each priority band. An item should not start before the items in its "Depends on" column have a passed `qa-report.md` (or at least an approved `architecture.md`, if the teams agree to overlap).
- **IDs**: `B-NN` is a backlog ID. It is not a feature ID. `F-NNN` IDs are assigned by `/feature`.

## Summary

| # | Priority | Item | Slug | Epic | Depends on | Feature ID |
|---|---|---|---|---|---|---|
| B-01 | Must | Admin access and protected admin area | `admin-access` | E6 | none | |
| B-02 | Must | Admin product management | `admin-product-management` | E6, E1 | B-01 | |
| B-03 | Must | Storefront product listing and detail | `storefront-catalog` | E1 | B-02 | |
| B-04 | Must | Shopping cart | `shopping-cart` | E2 | B-03 | |
| B-05 | Must | Checkout with cash on delivery | `checkout-cod` | E3 | B-04 | |
| B-06 | Must | Admin order management | `admin-order-management` | E6, E3 | B-01, B-05 | |
| B-07 | Must | Customer order history | `customer-order-history` | E3 | B-05 | |
| B-08 | Should | Order confirmation email | `order-confirmation-email` | E5 | B-05 | |
| B-09 | Should | Vietnamese shopper UI and language switcher | `shopper-localisation` | cross-cutting | B-03 | |
| B-10 | Should | Product categories and category browsing | `product-categories` | E1, E6 | B-02, B-03 | |
| B-11 | Should | Product search and filters | `product-search` | E1 | B-03 (B-10 for category filter) | |
| B-12 | Should | Product variants (size, colour) | `product-variants` | E1, E6 | B-02, B-04 | |
| B-13 | Should | Cart merge on sign-in | `cart-merge` | E2 | B-04 | |
| B-14 | Should | Online payment at checkout | `online-payment` | E4 | B-05, B-06 | |
| B-15 | Should | Guest checkout | `guest-checkout` | E3 | B-05, B-08 | |
| B-16 | Could | Order status notifications | `order-status-notifications` | E5 | B-06, B-08 | |
| B-17 | Could | Refunds for online payments | `payment-refunds` | E4, E6 | B-14 | |
| B-18 | Could | Shipping fee rules by region | `shipping-fee-rules` | E3, E6 | B-05 | |
| B-19 | Could | Admin customer management | `admin-customer-management` | E6 | B-01, B-07 | |
| B-20 | Could | Live order status updates | `live-order-status` | E7 | B-07 | |

**Count**: 7 Must, 8 Should, 5 Could (20 items). Won't-have items are listed in the parking lot at the end.

## MVP definition

The first releasable slice is the smallest product that lets a real customer buy a real product end to end, and lets the store operate it without database access:

> An admin signs in, creates and publishes products with a price, stock and an image. A signed-in customer browses the published products, adds them to a cart, places an order paid by cash on delivery, and sees the order and its status in their account. The admin sees the new order, moves it through fulfilment, and can cancel it, which returns the stock.

**MVP items, in delivery order**: B-01 → B-02 → B-03 → B-04 → B-05 → B-06 → B-07. B-06 and B-07 both depend only on B-05 and can run in parallel.

The MVP is releasable when:
1. all seven items have `qa-report.md` with `status: passed`;
2. the product owner has answered the questions marked "blocks MVP release" below (currency, shopper language, shipping fee, legal pages);
3. a full purchase has been run on a staging environment: admin creates a product → customer orders it → admin marks it delivered → stock and order history are correct.

Deliberately **not** in the MVP: online payment, email, categories, search, variants, guest checkout. Each one has a Should item. See "Decisions" for why.

## Decisions (draft, for product owner review)

| # | Decision | Rationale |
|---|---|---|
| D1 | The MVP takes **cash on delivery (COD) only**. Online payment is B-14. | The payment gateway is undecided, and a gateway integration (contract, sandbox, webhooks, reconciliation) is the riskiest and slowest item in the vision. COD is widely used in Vietnamese e-commerce, which makes it a credible first payment method. It lets us ship and learn before the gateway question is answered. |
| D2 | The MVP **requires sign-in at checkout**. Guests can browse and fill a cart, but they sign in or register to place an order. Guest checkout is B-15. | Registration already exists in the skeleton. Guest checkout needs order lookup without an account and a confirmation email (B-08), which doubles the checkout scope. We accept some conversion loss in exchange for a smaller first release. |
| D3 | **One sellable unit per product** in the MVP. Variants come in B-12. | Variants touch admin, catalog, cart and stock at once. A single unit per product keeps B-02 to B-05 small. The architect is asked to keep variants possible later (see Q8). |
| D4 | **Admin product management comes before the storefront.** | The storefront cannot be tested or demoed without data, and seed data alone does not let the business run the store. |
| D5 | **No categories in the MVP.** One paginated product list is enough for a small launch catalogue. | Categories are cheap to add later (B-10) and do not block a purchase. |
| D6 | **Customer order history is Must, the confirmation email is Should.** | Without either, the customer has no record of the order. Order history reuses existing auth and has no external dependency. Email needs a mail provider and sender domain, which are not set up yet. |
| D7 | **Prices are entered and shown tax-inclusive**, with no separate tax line in the MVP. | That is the norm for consumer prices in Vietnam, and it keeps checkout simple. It is an assumption (Q5). |

## Items

### B-01 Admin access and protected admin area
- **Priority**: Must · **Slug**: `admin-access` · **Epic**: E6 Admin · **Depends on**: none
- **Problem**: The skeleton only knows "signed-in user". Nothing tells an administrator apart from a customer, so no store-management screen can be built safely. We need a way to designate administrators without editing the database by hand, and an admin area that every later admin feature (products, orders, customers) plugs into. This item is deliberately small. It holds the authorisation boundary that B-02, B-06 and B-19 rely on, so it should be reviewed on its own.
- **Success metric**: 100% of admin pages and actions reject guests and non-admin users (covered by feature tests). An operator can make an existing user an admin, or remove the role, in under 2 minutes without database access.
- **Flag for tech-architect**: how the admin role is stored and how the first admin is bootstrapped.

### B-02 Admin product management
- **Priority**: Must · **Slug**: `admin-product-management` · **Epic**: E6 Admin, E1 Catalog · **Depends on**: B-01
- **Problem**: The store has no products and no way to add them. An admin needs to create, edit, publish or unpublish, and archive products. Each product has a name, a description, a price, a stock quantity and one main image, so that the storefront has something to sell and the business can run the catalogue without a developer. Products stay hidden until they are published, so that admins can prepare them in advance.
- **Success metric**: An admin creates and publishes a complete product (name, price, stock, image) in under 3 minutes. Zero published products have a missing price, a negative stock or a missing image. Prices are stored in minor units with no rounding loss, which is verified by tests.
- **Flag for tech-architect**: image storage and size limits; a product model that can take variants later (D3, Q8).

### B-03 Storefront product listing and detail
- **Priority**: Must · **Slug**: `storefront-catalog` · **Epic**: E1 Catalog · **Depends on**: B-02
- **Problem**: Visitors have nothing to look at. They need a paginated list of published products and a product detail page that shows the images, description, price and availability (in stock or out of stock). Unpublished or archived products must never appear. This is the entry point for every purchase and the page that most visitors land on.
- **Success metric**: Unpublished and archived products appear on 0 storefront pages (covered by tests). The product list and detail pages respond in under 500 ms (p95) with 1,000 published products in a production-like environment. After launch, at least 30% of product detail views lead to an add-to-cart, measured from order and cart data once B-04 ships.

### B-04 Shopping cart
- **Priority**: Must · **Slug**: `shopping-cart` · **Epic**: E2 Cart · **Depends on**: B-03
- **Problem**: A shopper cannot collect products before buying. Guests and signed-in customers need to add products, change quantities and remove lines. They need to see a subtotal that always reflects the current price, and they must be stopped from adding more than the available stock. A guest's cart must survive signing in or registering, because sign-in is required at checkout (D2). Merging two existing carts is out of scope (B-13).
- **Success metric**: The cart subtotal matches the sum of the current price times quantity in 100% of tested cases, including after an admin changes a price. No cart line can hold more than the available stock. A guest cart is kept after sign-in or registration in 100% of tested flows.

### B-05 Checkout with cash on delivery
- **Priority**: Must · **Slug**: `checkout-cod` · **Epic**: E3 Checkout & Orders · **Depends on**: B-04
- **Problem**: A customer with a cart cannot buy anything. A signed-in customer needs to enter a recipient name, phone number and delivery address, review the order total (subtotal plus the MVP shipping fee, see Q4), and place an order paid by cash on delivery. Placing an order locks the prices, decrements the stock and empties the cart. It must never oversell, and it must never create duplicate orders on a double submit or a retry. The customer lands on a confirmation page with the order number.
- **Success metric**: Zero oversold units and zero duplicate orders under concurrent and repeated submits (covered by tests). A customer with a filled cart places an order in 3 steps or fewer, and in under 2 minutes in a moderated test. After launch, at least 50% of checkouts that are started end in a placed order.
- **Flag for tech-architect**: stock decrement and idempotency strategy. Per `docs/README.md`, this item touches orders and stock, so spec-review hardening applies.

### B-06 Admin order management
- **Priority**: Must · **Slug**: `admin-order-management` · **Epic**: E6 Admin, E3 Checkout & Orders · **Depends on**: B-01, B-05
- **Problem**: Once orders arrive, the store has no way to see or fulfil them. An admin needs a list of orders, newest first and filterable by status, and an order detail view with the items, the recipient and the address. They need to move an order through its fulfilment statuses (see the glossary) and to cancel an order, which returns its stock. For COD, they also need to record that the payment was collected on delivery. Illegal status jumps (for example, delivered back to pending) must be refused.
- **Success metric**: A new order is visible to admins as soon as it is placed. Every allowed status transition works, and every disallowed one is rejected (covered by tests). Cancelling an order restores stock exactly once, even if the cancel is repeated. After launch, the median time from order placed to order confirmed is under 24 hours.

### B-07 Customer order history
- **Priority**: Must · **Slug**: `customer-order-history` · **Epic**: E3 Checkout & Orders · **Depends on**: B-05
- **Problem**: After placing an order, a customer has no record of it and no way to know whether it has shipped. Without email in the MVP (D6), that leads to support calls and lost trust. Signed-in customers need a "My orders" list and an order detail page that show the locked prices, the total, the delivery details and the current status. A customer must never see another customer's order.
- **Success metric**: Customers can read 0 orders that are not theirs (covered by authorisation tests). The order detail page shows the same totals as the order record in 100% of cases, including after the product price changes. After launch, fewer than 1 in 10 orders leads to a "where is my order" contact.

### B-08 Order confirmation email
- **Priority**: Should · **Slug**: `order-confirmation-email` · **Epic**: E5 Notifications · **Depends on**: B-05
- **Problem**: Customers expect a written confirmation in their inbox right after they order. It reassures them and gives them a reference outside the site. It is also a prerequisite for guest checkout (B-15), where the email is the customer's only record of the order.
- **Success metric**: 99% of placed orders trigger exactly one confirmation email within 5 minutes. No duplicate is sent on a retry (covered by tests with a fake mailer).
- **Flag for tech-architect**: mail provider and sender domain (an ops decision, see Q11).

### B-09 Vietnamese shopper UI and language switcher
- **Priority**: Should (it becomes Must before public launch if the product owner confirms a Vietnamese-speaking market, see Q6) · **Slug**: `shopper-localisation` · **Epic**: cross-cutting · **Depends on**: B-03 (it covers every shopper page that exists when it runs)
- **Problem**: The repository is English-only, but the likely shoppers read Vietnamese. Every shopper-facing string already goes through translation files keyed by English identifiers (`AGENTS.md`). This item delivers the full Vietnamese translation of the shopper UI, a way for shoppers to choose their language, and number and date formats that fit each language.
- **Success metric**: 100% of shopper-facing strings have a Vietnamese translation, checked by an automated missing-key check. Prices and dates use the locale format on every shopper page.

### B-10 Product categories and category browsing
- **Priority**: Should · **Slug**: `product-categories` · **Epic**: E1 Catalog, E6 Admin · **Depends on**: B-02, B-03
- **Problem**: Once the catalogue grows beyond a few dozen products, one flat list becomes hard to browse. Admins need to create categories and assign products to them. Shoppers need to browse the products of each category.
- **Success metric**: Every published product can be reached through at least one category. After launch, at least 40% of product detail views come from category pages.

### B-11 Product search and filters
- **Priority**: Should · **Slug**: `product-search` · **Epic**: E1 Catalog · **Depends on**: B-03 (B-10 for the category filter)
- **Problem**: Shoppers who know what they want cannot find it quickly. They need keyword search over product names and descriptions, with filters by price range, availability and category, and sorting by price and newest first. Vietnamese-language search has to tolerate missing diacritics, because many shoppers type without them.
- **Success metric**: Searches that return no results stay under 15% of all searches. A query typed without diacritics finds the same products as the same query with diacritics. Search results respond in under 700 ms (p95) with 10,000 products.
- **Flag for tech-architect**: the search engine choice (database full-text search or an external engine) and diacritic-insensitive matching.

### B-12 Product variants (size, colour)
- **Priority**: Should · **Slug**: `product-variants` · **Epic**: E1 Catalog, E6 Admin · **Depends on**: B-02, B-04
- **Problem**: Many products (clothing, shoes) are sold in options, and each option has its own stock and sometimes its own price. Without variants, admins have to create duplicate products. Admins need to define options and SKUs per product, and shoppers need to pick a variant before adding it to the cart.
- **Success metric**: Stock is tracked per SKU, and no variant can be oversold (covered by tests). Products created before variants keep working as single-SKU products without any manual migration by admins.

### B-13 Cart merge on sign-in
- **Priority**: Should · **Slug**: `cart-merge` · **Epic**: E2 Cart · **Depends on**: B-04
- **Problem**: A customer who added items on one device, and then fills a guest cart elsewhere before signing in, loses one of the two carts. The carts need to be merged on sign-in under a clear rule for duplicate lines and stock limits, so that no item silently disappears.
- **Success metric**: 0 lines are lost in a merge (covered by tests). Merged quantities never exceed the available stock, and the shopper is told when a quantity was reduced.

### B-14 Online payment at checkout
- **Priority**: Should · **Slug**: `online-payment` · **Epic**: E4 Payments · **Depends on**: B-05, B-06 · **Blocked by**: Q2, Q3
- **Problem**: Some customers prefer to pay up front, and COD causes refused deliveries and cash handling. Customers need to pay online through the chosen gateway at checkout. An order only becomes paid when the gateway has confirmed it, not when the customer is redirected back, and unpaid orders must not hold stock forever. This item covers payment initiation, confirmation through webhooks, and handling of failed or abandoned payments. Refunds are B-17.
- **Success metric**: 100% of payments confirmed by the gateway are reflected on the order, even if the customer closes the browser (covered by tests with gateway webhook fakes). Zero orders are double-charged or double-confirmed on a webhook replay. Stock held by abandoned payments is released within the agreed timeout.
- **Flag for tech-architect**: gateway integration, webhook verification and idempotency, stock reservation with expiry. Spec-review applies.

### B-15 Guest checkout
- **Priority**: Should · **Slug**: `guest-checkout` · **Epic**: E3 Checkout & Orders · **Depends on**: B-05, B-08 · **Blocked by**: Q7
- **Problem**: Asking for registration before the first purchase is a well-known cause of checkout abandonment. Guests should be able to order with an email address and a phone number, get the confirmation email, and look up their order later without an account.
- **Success metric**: The checkout completion rate for first-time shoppers rises by at least 10 percentage points against the D2 baseline. A guest can never read another guest's order (covered by tests).

### B-16 Order status notifications
- **Priority**: Could · **Slug**: `order-status-notifications` · **Epic**: E5 Notifications · **Depends on**: B-06, B-08
- **Problem**: Customers have to log in to find out that their order shipped or was cancelled. An email (and later, perhaps an SMS or Zalo message, see Q11) on the key status changes cuts down "where is my order" contacts.
- **Success metric**: Each tracked status change sends exactly one notification within 5 minutes. "Where is my order" contacts drop by 30% against the B-07 baseline.

### B-17 Refunds for online payments
- **Priority**: Could · **Slug**: `payment-refunds` · **Epic**: E4 Payments, E6 Admin · **Depends on**: B-14
- **Problem**: When a paid order is cancelled, an admin has to refund it outside the system, and the order record no longer matches the money. Admins need to issue full refunds (and possibly partial ones) through the gateway from the order page, with the refund status recorded on the order.
- **Success metric**: 100% of refunds issued from the admin match the gateway records in a weekly reconciliation. No refund is ever issued twice.

### B-18 Shipping fee rules by region
- **Priority**: Could · **Slug**: `shipping-fee-rules` · **Epic**: E3 Checkout & Orders, E6 Admin · **Depends on**: B-05
- **Problem**: A single flat fee (Q4) either overcharges nearby customers or loses money on remote deliveries. Admins need to set shipping fees by province and, optionally, a free-shipping threshold. That needs a structured address (province, then ward) instead of free text.
- **Success metric**: The shipping fee shown at checkout equals the configured rule in 100% of tested addresses. The average shipping cost absorbed by the store per order falls against the flat-fee baseline.

### B-19 Admin customer management
- **Priority**: Could · **Slug**: `admin-customer-management` · **Epic**: E6 Admin · **Depends on**: B-01, B-07
- **Problem**: Support staff cannot look up a customer and their orders when the customer calls. Admins need a customer list with search, a customer detail page with their orders, and the ability to deactivate abusive accounts.
- **Success metric**: An admin finds a customer and their latest order in under 30 seconds. A deactivated customer can no longer sign in or place orders (covered by tests).

### B-20 Live order status updates
- **Priority**: Could · **Slug**: `live-order-status` · **Epic**: E7 Real-time · **Depends on**: B-07 (more useful after B-14)
- **Problem**: A customer looking at their order page (for example, waiting for an online payment to be confirmed) sees stale data until they reload. The order status should update live when it changes.
- **Success metric**: A status change appears on an open order page within 5 seconds, without a reload. Customers never receive updates about orders that are not theirs (covered by tests).

## Assumptions & open questions

"Blocks" names the item whose G1 (requirements approval) cannot pass without an answer. "Assumed for now" is what the business analyst should use until the product owner answers.

| # | Question | Assumed for now | Blocks |
|---|---|---|---|
| Q1 | **Market and currency.** Which country do we sell in, and in which currency? | Vietnam only, **VND** only, single currency. VND is shown without decimals. | Not blocking under the assumption. Blocks MVP release. Affects B-02, B-05 (price entry and display). Flag for tech-architect: currency minor-unit exponent. |
| Q2 | **MVP payment method.** Is COD-only acceptable for the first release (D1)? | Yes, COD only. | B-05 (if the answer is no, B-14 becomes Must and the MVP waits for Q3). |
| Q3 | **Payment gateway.** Which provider (for example VNPay, MoMo, ZaloPay, PayOS, Stripe), and which methods (cards, QR, e-wallets, bank transfer)? Is there a merchant contract already? | None chosen. | B-14, B-17. |
| Q4 | **Shipping.** Free shipping, one flat fee, or a fee per region? Who delivers (own staff or a carrier such as GHN or GHTK), and do we need carrier integration? | One flat fee per order, set by the product owner, with no carrier integration. Region rules come in B-18. | B-05 (needs the fee rule). Blocks MVP release. |
| Q5 | **Tax and invoices.** Are prices VAT-inclusive? Do we need to issue e-invoices? | Prices are VAT-inclusive, with no tax line (D7). E-invoices are handled outside the system for the MVP. | Not blocking under the assumption. Needs a legal or accounting answer before launch. |
| Q6 | **Shopper UI languages.** Vietnamese only, or Vietnamese and English? Which is the default? What language is the admin UI in? | Shopper UI: Vietnamese by default and English second, through translation keys from day one. Admin UI: English for the MVP. | B-09 (it becomes Must if Vietnamese is required at launch). Blocks MVP release. |
| Q7 | **Guest checkout.** Must guests be able to order without an account at launch (D2)? | No. Sign-in is required, and guest checkout is B-15. | B-05 scope, B-15. |
| Q8 | **Product range.** What do we sell, how many products are there at launch, and do they need variants on day one? | A small catalogue (under 200 products) with no variants needed at launch (D3). | B-02 (if variants are needed on day one, B-12 becomes Must and comes right after B-02). |
| Q9 | **Admins.** How many people run the store? Do they need different permissions (for example, staff who can only fulfil orders)? | 1–3 admins, all with the same full permissions. No staff roles. | B-01. |
| Q10 | **Order and returns policy.** Can customers cancel an order themselves? What is the return and refund policy for COD orders? | Only admins cancel orders in the MVP. Returns are handled offline. | B-06. |
| Q11 | **Communication channels.** Which email sender domain or provider do we use? Do customers expect SMS or Zalo notifications? | Email only, with the provider to be decided (ops and tech-architect). | B-08, B-16. |
| Q12 | **Legal and compliance.** Vietnamese e-commerce sites selling goods are generally expected to notify the Ministry of Industry and Trade, publish terms, privacy and return policies, and comply with personal data rules (Decree 13/2023). Who owns this? | Legal pages are static content provided by the product owner. They are not a feature item. | Blocks MVP release, not development. Affects B-05 and B-07 (personal data). |
| Q13 | **Delivery address format.** Free text, or a structured province/ward selection (Vietnam's administrative units changed in 2025)? | MVP: free-text address plus a required phone number. Structured address comes with B-18. | B-05. |
| Q14 | **Stock policy.** Can products be sold when out of stock (backorder or pre-order)? | No. Out-of-stock products are shown but cannot be added to the cart. | B-03, B-04. |

## Parking lot (Won't have, this time)

Recorded so that they are not re-proposed without new evidence:
- multi-currency and international shipping (revisit after Q1);
- coupons, discount codes and promotions;
- product reviews and ratings, and wishlists;
- product image galleries and zoom (the MVP has one main image);
- saved customer addresses, and customer self-cancellation;
- multi-vendor or marketplace features;
- carrier API integration (shipping labels, tracking), which depends on Q4.
