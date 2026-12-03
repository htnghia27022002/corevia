# Feature catalogue (draft, for product owner approval)

Owned by the `product-manager` agent. This is the complete list of candidate features for **a reusable, configurable commerce platform**. It sells physical goods, digital downloads, online courses and tests/exams. It can be set up quickly for each new client by switching modules on or off and configuring branding, settings and providers.

The product owner reviews this catalogue and fills in the "Decision" column. The delivery backlog (`backlog.md`) and all further documentation are derived from the approved catalogue. Nothing in this file is approved yet.

## How to read this catalogue

- **ID**: `<DOMAIN>-NN`. IDs may still be renumbered while this catalogue is in draft. From the first approval on, they are frozen and never reused, even for rejected features. They are not feature folder IDs: `F-NNN` IDs are assigned later by `/feature`.
- **Feature size**: each row is meant to go through one pass of the delivery workflow (requirements → architecture → development → review → QA). If the business analyst finds a row too big, it is split here into `-a` / `-b` rows.
- **Actors** (see `vision.md`):

  | Code | Actor | Code | Actor |
  |---|---|---|---|
  | OP | Platform operator (our team, setting up client deployments) | WH | Warehouse staff |
  | AD | Store admin (the client's administrator) | AC | Accountant |
  | ED | Content editor | IN | Instructor |
  | SP | Order/support staff | GU | Guest |
  | CU | Customer (called a learner when enrolled in a course or test) | | |

- **MoSCoW** (for the platform as a whole): **Must** = the platform is not viable without it. **Should** = important, expected soon. **Could** = valuable, done if there is capacity. Won't-have ideas are in the parking lot.
- **Release** (proposed): **MVP**, **R2** or **R3+**. See the roadmap.
- **Depends on**: features that must be delivered first. "Q-n" is an open question that must be answered first.
- **Decision**: left empty. The product owner marks **yes**, **no** or **later**, with an optional comment.

## Summary

| Domain | Prefix | Items | MVP | R2 | R3+ |
|---|---|---|---|---|---|
| Platform & Configuration (incl. product types) | PLT | 19 | 8 | 6 | 5 |
| Storefront | SF | 13 | 5 | 5 | 3 |
| CMS | CMS | 10 | 2 | 3 | 5 |
| Catalog | CAT | 12 | 3 | 6 | 3 |
| Learning (LMS) | LRN | 17 | 5 | 8 | 4 |
| Assessment | ASM | 17 | 4 | 9 | 4 |
| Orders | ORD | 13 | 3 | 5 | 5 |
| Customers | CUS | 11 | 1 | 5 | 5 |
| Payments (incl. tax and invoicing) | PAY | 12 | 2 | 7 | 3 |
| Warehouse / Inventory | INV | 15 | 3 | 4 | 8 |
| Shipping | SHP | 10 | 1 | 4 | 5 |
| Promotions | PRM | 8 | 0 | 1 | 7 |
| Reporting | RPT | 8 | 0 | 3 | 5 |
| Administration | ADM | 12 | 2 | 7 | 3 |
| Integrations | INT | 8 | 0 | 1 | 7 |
| **Total** | | **185** | **39** | **74** | **72** |

By priority: **41 Must** (all 39 MVP items, plus ADM-02 and PLT-07 in R2), **82 Should** and **62 Could**.

## Proposed decisions behind the MVP

| # | Proposed decision | Rationale |
|---|---|---|
| D1 | **The MVP proves the generic core with two product types**: physical (stock and shipping) and course (enrollment), with a quiz embedded in a course (assessment). Digital downloads, standalone paid tests, bundles and subscriptions come later. | These two types are the most different from each other: one is shipped from stock, the other grants access. If checkout, orders and payments handle both in one mixed order, the fulfilment model is proven, and the other types are incremental. |
| D2 | **One online payment gateway in the MVP. No COD.** COD is PAY-03 in R2. | Courses need instant confirmation of payment to grant access, so COD does not fit them. One gateway serves both product types. COD is still important for physical goods in Vietnam, so it comes right after the MVP. |
| D3 | **Sign-in is required at checkout.** Guest checkout (SF-09) comes later, and only for physical and digital items. | Enrollments and test attempts belong to an account, so most course and test buyers need one anyway. |
| D4 | **Simple physical products** (one SKU each), **one default warehouse** and **one flat shipping fee** in the MVP. | Variants, several warehouses and carrier integration do not change the generic core. Stock is still recorded as movements (INV-02), so that several warehouses can be added later. |
| D5 | **Objective, auto-graded questions only** in the MVP (single choice, multiple choice, true/false). Fill-in, essays and the manual grading queue come in R2. | Auto-grading proves the attempt lifecycle: timer, attempt limit, pass mark and course completion. Manual grading adds a whole staff workflow (Q23). |
| D6 | **Lifetime course access only** in the MVP. Time-limited access and drip content come in R2. | Lifetime access needs no expiry jobs or reminders. Access rules are added to an enrollment model that already exists. |
| D7 | **Only full admins in the back office** in the MVP. Admins author courses and questions. Staff accounts, roles and instructor workspaces come in R2. | 1–3 people run each client store at launch (Q10). Roles are a Must for R2. |
| D8 | **Modules can be switched on and off, and the product-type framework is in the MVP.** | The value of a reusable platform is proven only if a "courses only" client can turn warehouse and shipping off from the start. Retrofitting toggles later means touching every feature again. |
| D9 | **Recommended tenancy: single-tenant per client** (one deployment and one database per client). | It is simpler to build and test, keeps client data isolated, allows per-client upgrades and customisation, and has a lower compliance risk. Multi-tenant SaaS pays off only when there are many small clients on standard plans. This is an early ADR (Q2). |
| D10 | **Prices are VAT-inclusive, and reviews are generic.** Reviews (CAT-11) cover any product type, including courses. | VAT-inclusive prices are the consumer norm in Vietnam. One review system avoids building two. |

## Platform & Configuration (PLT)

What makes the platform reusable per client, and the generic product model that the other domains plug into.

### Configuration

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| PLT-01 | Module toggles | Turn platform modules (Learning, Assessment, Warehouse, Shipping, Promotions, Blog, Reviews…) on or off per deployment. Disabled modules disappear from the storefront, the back office, the settings and the allowed product types. | OP | Must | MVP | ADM-01 | |
| PLT-02 | Store settings | Store name, contact and legal business information, currency, default locale, time zone, tax mode (prices with or without VAT) and order number format. | OP, AD | Must | MVP | ADM-01, Q1 | |
| PLT-03 | Branding basics | Logo, favicon, primary and secondary colours and fonts, applied to the storefront and to emails without code changes. | OP, AD | Must | MVP | PLT-02 | |
| PLT-04 | Theme options | Configurable layout options (header style, home page layout, product card style) and a controlled custom CSS slot per client. | OP, AD | Should | R2 | PLT-03 | |
| PLT-05 | Storefront localisation | Set which storefront languages are enabled and which is the default (for example Vietnamese and English), with a language switcher and locale formats for prices and dates. | OP, GU, CU | Must | MVP | PLT-02, Q7 | |
| PLT-06 | Translatable content | Edit products, categories, courses, questions and CMS content in each enabled language. | AD, ED, IN | Could | R3+ | PLT-05 | |
| PLT-07 | Roles and permissions | Predefined roles (admin, content editor, order/support, warehouse, accountant, instructor) with a permission matrix enforced on every back-office action. | AD | Must | R2 | ADM-02 | |
| PLT-08 | Custom roles | Admins create their own roles from the permission catalogue. | AD | Could | R3+ | PLT-07 | |
| PLT-09 | Payment method configuration | Enable the payment providers available in this deployment, enter their credentials, switch between sandbox and live, and choose which methods checkout offers. | OP, AD | Must | MVP | PLT-01, Q3 | |
| PLT-10 | Shipping method configuration | Enable shipping methods and carrier providers per deployment, with credentials and the methods offered at checkout. | OP, AD | Should | R2 | SHP-01 | |
| PLT-11 | Order and fulfilment rules | Configurable rules such as the stock reservation timeout, auto-completing digital lines, the customer cancellation window, and auto-completing an order N days after delivery. | AD | Should | R2 | ORD-02 | |
| PLT-12 | Seed and demo data packs | One-command demo data per vertical (a physical shop, a course academy, a mixed store) for demos, QA and client onboarding. | OP | Must | MVP | LRN-06, ASM-08, SF-05 | |
| PLT-13 | Client onboarding checklist | A back-office checklist that tracks setup steps (branding, settings, legal pages, payment, first product, first course, test order) and shows how complete the store is. | OP, AD | Should | R2 | PLT-01, PLT-03, PLT-09 | |
| PLT-14 | Configuration export and import | Export a deployment's configuration (modules, settings, branding, roles) and import it into another, for staging-to-production copies and client templates. | OP | Could | R3+ | PLT-07 | |

### Product types and fulfilment

Every product has a type. The type decides whether it needs shipping and stock, whether the buyer must have an account, and what happens when the order line is paid. Checkout, orders, payments and promotions are shared by all types, and one order can mix types.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| PLT-15 | Product type and fulfilment framework | Admins pick a type for each product, from the types allowed by the enabled modules. Each type declares its rules (needs shipping, needs stock, needs an account), and each order line is fulfilled and tracked by its type's fulfilment step. | AD | Must | MVP | CAT-01, PLT-01 | |
| PLT-16 | Physical product type | Physical products have a weight and dimensions, are stock-tracked, require a delivery address and shipping at checkout, and are fulfilled by shipment. | AD | Must | MVP | PLT-15, INV-01 | |
| PLT-17 | Digital download type | Files are delivered as expiring, download-limited links after payment, with no shipping and no stock. | AD, CU | Should | R2 | PLT-15, PAY-02 | |
| PLT-18 | Bundles | Sell several products, which can be of different types (for example a book plus a course), as one product at a bundle price. Each component is fulfilled by its own type. | AD, CU | Should | R3+ | PLT-15, PLT-17 | |
| PLT-19 | Subscriptions and memberships | Recurring plans that give access to a set of courses or tests, or member pricing, with renewal, cancellation and failed-payment handling. | CU, AD | Could | R3+ | PLT-15, PAY-02, LRN-08 | |

The course type is delivered by **LRN-05**, and the test/exam type by **ASM-13**.

## Storefront (SF)

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| SF-01 | Home page | A landing page with category entry points, newest products and courses, and store information. CMS banners and sections plug in later. | GU, CU | Must | MVP | SF-02 | |
| SF-02 | Category and product listing | Paginated lists of published products of all enabled types, per category and for the whole store, sortable by newest and by price. | GU, CU | Must | MVP | CAT-01, CAT-02 | |
| SF-03 | Product detail page | Images, description, price and add-to-cart, with type-specific sections: availability for physical items; curriculum, instructor and what is included for courses. | GU, CU | Must | MVP | CAT-03, PLT-16, LRN-01 | |
| SF-04 | Shopping cart | A cart that mixes product types, with a live subtotal at current prices and quantities limited by stock for physical items. Courses can only be added once, and a course the customer already owns cannot be added. A guest's cart survives sign-in. | GU, CU | Must | MVP | SF-03, CUS-01 | |
| SF-05 | Checkout and order placement | A signed-in customer reviews the cart. A delivery address and the shipping fee are only asked for when the cart has physical items. Placing the order locks prices, reserves stock, never creates duplicates, and hands over to payment. | CU | Must | MVP | SF-04, SHP-01, INV-03 | |
| SF-06 | Keyword search | Search across products, courses and tests. Vietnamese queries match with or without diacritics. | GU, CU | Should | R2 | SF-02 | |
| SF-07 | Faceted filters | Filter by product type, price range, availability, brand, course level and attributes, with result counts. | GU, CU | Should | R2 | SF-06, CAT-05 | |
| SF-08 | Cart merge on sign-in | Merge a guest cart into a saved customer cart under clear rules for duplicate lines, owned courses and stock limits. | CU | Should | R2 | SF-04 | |
| SF-09 | Guest checkout | Guests order physical and digital items with an email and a phone number. Courses and tests still require an account. | GU | Should | R2 | SF-05, PAY-03, Q8 | |
| SF-10 | Guest order lookup | Look up an order's status with the order number and phone or email. | GU | Should | R2 | SF-09 | |
| SF-11 | Wishlist | Save products and courses to a wishlist and move them to the cart. | CU | Could | R3+ | CUS-01 | |
| SF-12 | Related and recommended products | "Related" and "frequently bought together" blocks on product, course and cart pages. | GU, CU | Could | R3+ | CAT-10 | |
| SF-13 | Back-in-stock alerts | Subscribe to an out-of-stock physical product and get an email when it is available again. | GU, CU | Could | R3+ | INV-01, ADM-05 | |

## CMS (CMS)

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| CMS-01 | Static content pages | Create and publish rich-text pages (about, terms, privacy, refund and returns policy, shipping policy), linked from the storefront. | ED, AD | Must | MVP | ADM-01 | |
| CMS-02 | Banners | Home page banners and sliders with a link, display order, start/end schedule and separate desktop/mobile images. | ED | Should | R2 | SF-01 | |
| CMS-03 | Navigation menus | Editable header and footer menus that link to categories, pages, courses, collections or URLs. | ED | Must | MVP | CMS-01, CAT-02 | |
| CMS-04 | Home page featured sections | Arrange curated sections (featured courses, new arrivals, a collection) on the home page. | ED | Should | R3+ | CMS-02, CAT-08 | |
| CMS-05 | SEO metadata | Editable slug, meta title, meta description and social image for products, courses, categories and pages, with canonical URLs and structured data (Product, Course). | ED | Should | R2 | CAT-01, CMS-01 | |
| CMS-06 | XML sitemap and robots | An automatically generated sitemap that updates when content is published, and a configurable robots file. | ED | Should | R2 | CMS-05 | |
| CMS-07 | URL redirects | Manage permanent redirects, and create one automatically when a slug changes. | ED | Could | R3+ | CMS-05 | |
| CMS-08 | Media library | A shared library to upload, browse, reuse and add alt text to content images. | ED | Could | R3+ | ADM-01 | |
| CMS-09 | Blog | Posts with categories, authors and scheduled publishing, and storefront blog pages. | ED, GU | Could | R3+ | CMS-05, CMS-08 | |
| CMS-10 | Landing page builder | Compose campaign pages from reusable blocks (banner, product or course grid, text, countdown). | ED | Could | R3+ | CMS-02, CMS-04 | |

## Catalog (CAT)

Shared by all product types. Type-specific details live in PLT, LRN and ASM.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| CAT-01 | Product management | Create, edit, publish, unpublish and archive products with a name, description, SKU and price (in the store currency, in minor units). Drafts stay hidden. | AD | Must | MVP | ADM-01, PLT-02 | |
| CAT-02 | Category management | A nested category tree with display order. Products of any type can be assigned to one or more categories. | AD | Must | MVP | CAT-01 | |
| CAT-03 | Product images | Upload several images per product, reorder them, choose the main image and add alt text. | AD | Must | MVP | CAT-01 | |
| CAT-04 | Product variants | Options such as size and colour on physical products, generating SKUs with their own price, stock and image. | AD, CU | Should | R2 | PLT-16, INV-02, Q9 | |
| CAT-05 | Attributes and specifications | Typed attributes grouped in attribute sets, shown on the product page and used by filters. | AD | Should | R2 | CAT-01 | |
| CAT-06 | Brands | Brand records with a logo, a brand page and a brand filter. | AD, ED | Could | R3+ | SF-07 | |
| CAT-07 | Sale price and price scheduling | A compare-at price and a scheduled sale price with a start and end time, for any product type. | AD | Should | R2 | CAT-01 | |
| CAT-08 | Collections | Manual or rule-based groupings (for example "New arrivals" or "Exam prep") used in menus and on the home page. | AD, ED | Should | R3+ | CAT-01 | |
| CAT-09 | Product import and export | Bulk create and update products, prices and stock from CSV/Excel, with a validation report, and export in the same format. | AD | Should | R2 | CAT-01, INV-02 | |
| CAT-10 | Related, cross-sell and upsell links | Manually link products to each other as related items, cross-sells or upsells. | AD | Could | R3+ | CAT-01 | |
| CAT-11 | Reviews and ratings | Verified buyers and enrolled learners rate and review a product, course or test. The average rating appears on the detail page. | CU, GU | Should | R2 | ORD-02, LRN-06 | |
| CAT-12 | Review moderation | Staff approve, reject or reply to reviews, and handle reviews reported as abusive. | SP, ED, IN | Should | R2 | CAT-11, PLT-07 | |

## Learning (LRN)

Online courses: structure, content, enrollment, access, progress and certificates. Course reviews are covered by CAT-11.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| LRN-01 | Course builder | Create courses with ordered modules and lessons, an instructor name and bio, a cover image, a level and an estimated duration, with a draft or published state. | AD | Must | MVP | CAT-01, PLT-01 | |
| LRN-02 | Text and file lessons | Rich-text lessons and downloadable attachments, available only to enrolled learners. | AD, CU | Must | MVP | LRN-01 | |
| LRN-03 | Video lessons | Video lessons that play only for enrolled learners, through the chosen video hosting, with no public video URLs. | AD, CU | Must | MVP | LRN-01, Q21 | |
| LRN-04 | Live session lessons | A scheduled session with a date, time and meeting link, shown to enrolled learners, with a reminder before it starts and an optional recording afterwards. | AD, IN, CU | Should | R2 | LRN-01, ADM-05 | |
| LRN-05 | Course purchase and enrollment | The course product type. When a course line is paid, exactly one enrollment is created and the learner gets an access email. A refund revokes the access. | CU, AD | Must | MVP | PLT-15, LRN-01, PAY-02 | |
| LRN-06 | My courses and course player | The learner's course list, lesson navigation, marking lessons complete, resuming, and the progress percentage. A course is complete when all required lessons are done and any required quiz is passed. | CU | Must | MVP | LRN-05, LRN-02 | |
| LRN-07 | Manual and bulk enrollment | Staff enroll or unenroll learners one by one or from a CSV file (for example for complimentary access), with a recorded reason. | AD, SP | Should | R2 | LRN-05 | |
| LRN-08 | Time-limited access | Course products grant either lifetime access or access for N days. Learners get expiry reminders, and staff can extend access. | AD, CU | Should | R2 | LRN-05 | |
| LRN-09 | Drip content | Unlock lessons or modules by days since enrollment, on a fixed date, or after the previous lesson is completed. | AD, CU | Should | R2 | LRN-06 | |
| LRN-10 | Free preview lessons | Mark lessons as free previews that guests can watch from the course page. | AD, GU | Should | R2 | LRN-06 | |
| LRN-11 | Instructor profiles and workspace | Instructor accounts with a public profile. Instructors author their own courses and see their own learners, questions and grading. | IN, AD | Should | R2 | LRN-01, PLT-07 | |
| LRN-12 | Learner progress reports | Staff see progress and completion per course and per learner, with an export. | AD, IN | Should | R2 | LRN-06 | |
| LRN-13 | Certificates | Branded PDF certificates issued on course completion or on passing an exam, each with a unique public verification link. | CU, AD | Should | R2 | LRN-06, PLT-03, Q22 | |
| LRN-14 | Course Q&A | Learners ask questions on a lesson. Instructors and staff answer them, and the learner is notified. | CU, IN | Could | R3+ | LRN-11 | |
| LRN-15 | Corporate seats | A company buys N seats for a course, assigns learners to them, and sees seat usage and progress. | CU, AD | Could | R3+ | LRN-07, CUS-06, Q17 | |
| LRN-16 | Learning paths | An ordered series of courses (and exams), with overall progress and a path certificate. | AD, CU | Could | R3+ | LRN-13 | |
| LRN-17 | SCORM/xAPI package import | Import standard e-learning packages as lessons and track their completion. | AD | Could | R3+ | LRN-06 | |

## Assessment (ASM)

Question banks, quizzes and exams, either embedded in courses or sold on their own.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| ASM-01 | Question bank (objective types) | Single-choice, multiple-choice and true/false questions with an explanation, categories, tags and difficulty, searchable in the back office. | AD | Must | MVP | ADM-01, PLT-01 | |
| ASM-02 | Fill-in-the-blank questions | Questions with one or more accepted answers and matching rules (case, diacritics, spaces). | AD | Should | R2 | ASM-01 | |
| ASM-03 | Essay questions | Free-text (and optional file upload) answers that are scored manually against a rubric. | AD, IN | Should | R2 | ASM-01, Q23 | |
| ASM-04 | Rich media in questions | Images and audio (for example listening tests) in questions and answer options. | AD | Should | R2 | ASM-01 | |
| ASM-05 | Question import and export | Bulk import and export questions with an Excel template, with a validation report. | AD | Should | R2 | ASM-01 | |
| ASM-06 | Quiz and exam builder | Assemble a quiz from selected questions, with a time limit, an attempt limit, a pass mark, shuffling of questions and options, and settings for when results and answers are shown. | AD | Must | MVP | ASM-01 | |
| ASM-07 | Quizzes in courses | Place a quiz as a lesson in a course module, and optionally require passing it for course completion. | AD | Must | MVP | ASM-06, LRN-01 | |
| ASM-08 | Attempts and auto-grading | Learners start, answer, autosave and submit attempts. The timer runs on the server and auto-submits at expiry. There is only one active attempt per learner, attempt limits are enforced, and correct answers never reach the browser before submission. Objective answers are graded at once, with pass or fail. | CU | Must | MVP | ASM-07, LRN-06 | |
| ASM-09 | Random draw from the bank | Draw rules by category, tag and difficulty, so that each attempt gets its own question set. | AD | Should | R2 | ASM-06 | |
| ASM-10 | Manual grading queue | A queue of attempts waiting for grading, with rubric scoring, feedback and result release. The final score is recalculated. | IN, AD | Should | R2 | ASM-03, PLT-07 | |
| ASM-11 | My results and attempt review | Learners see their attempt history, scores and pass/fail, and review their answers within the visibility settings. | CU | Should | R2 | ASM-08 | |
| ASM-12 | Results and analytics | Pass rate, score distribution, and per-question difficulty and answer breakdown for each quiz or exam, with an export. | AD, IN | Should | R2 | ASM-08 | |
| ASM-13 | Standalone paid tests | The test/exam product type. Buying it grants N attempts within a validity period, from its own landing page. Extra attempts can be bought. | CU, AD | Should | R2 | PLT-15, ASM-08, PAY-02 | |
| ASM-14 | Exam windows and scheduled sessions | Exams that open and close at set times, or scheduled sessions that all candidates start together. | AD, CU | Should | R3+ | ASM-13 | |
| ASM-15 | Sections and weighted scoring | Multi-section exams with their own time and score per section, question weights and optional negative marking. | AD | Could | R3+ | ASM-06 | |
| ASM-16 | Practice mode | Untimed attempts with instant per-question feedback that do not count toward the official result. | CU | Could | R3+ | ASM-08 | |
| ASM-17 | Advanced integrity and proctoring | Tab-switch and focus-loss logging, a full-screen requirement, a device or IP lock, and optional webcam proctoring through a provider. | AD, CU | Could | R3+ | ASM-08, Q24 | |

## Orders (ORD)

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| ORD-01 | Back-office order list and detail | Orders filterable by status, date, payment status and product type, and an order page with the lines, customer, address, totals and payment. | SP, AD | Must | MVP | SF-05 | |
| ORD-02 | Order and line status workflow | The order status is derived from each line's fulfilment status (shipment for physical items, enrollment for courses), with only allowed transitions and a status history. Cancelling releases or returns the stock and revokes access exactly once. | SP, AD | Must | MVP | ORD-01, INV-02, PLT-15 | |
| ORD-03 | My orders | Customers see their orders with locked prices, totals and per-line status, with links to their courses. | CU | Must | MVP | SF-05 | |
| ORD-04 | Order timeline and internal notes | A chronological log of status, payment, shipment and enrollment events, plus internal staff comments. | SP | Should | R2 | ORD-02 | |
| ORD-05 | Manual order creation | Staff create orders for customers who order by phone or chat (Facebook, Zalo), using the same pricing, stock and fulfilment rules. | SP | Should | R2 | ORD-02, CUS-03 | |
| ORD-06 | Customer self-cancellation | Customers cancel an order before it is confirmed or shipped, within the configured window. | CU | Should | R3+ | ORD-02, PLT-11 | |
| ORD-07 | Order editing before fulfilment | Staff change items, quantities or the address of an unfulfilled order. Totals, stock and payment are reconciled. | SP | Could | R3+ | ORD-04 | |
| ORD-08 | Return requests (RMA) | Customers request returns of delivered physical items within the return window, with a reason and photos. Staff approve or reject them. | CU, SP | Should | R2 | ORD-02, Q11 | |
| ORD-09 | Return receipt and restock | Warehouse staff receive and inspect returns, then restock or write off the items, which triggers the refund. | WH, SP | Should | R2 | ORD-08, PAY-06 | |
| ORD-10 | Exchanges | Replace a returned item with another size, colour or product, without a refund and a new order. | CU, SP | Could | R3+ | ORD-09, CAT-04 | |
| ORD-11 | Buy again | Add all the physical items of a past order back to the cart. | CU | Could | R3+ | ORD-03 | |
| ORD-12 | COD risk controls | Record order verification calls, flag phone numbers with refused deliveries, and hold risky COD orders before shipping. | SP | Should | R2 | PAY-03, ORD-04 | |
| ORD-13 | Partial shipments and order splitting | Ship physical lines in several parcels or from several warehouses, and track each part. | WH, SP | Could | R3+ | INV-09, SHP-04 | |

## Customers (CUS)

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| CUS-01 | Customer accounts | Register, sign in, sign out, reset the password and edit the profile (name, email, phone) on the storefront, in the enabled languages. | GU, CU | Must | MVP | PLT-05 | |
| CUS-02 | Address book | Save several delivery addresses with a default, and pick one at checkout. | CU | Should | R2 | SHP-02 | |
| CUS-03 | Back-office customer list and profile | Search customers and see their profile, orders, enrollments, test results, addresses and internal notes. | SP, AD | Should | R2 | PLT-07, ORD-01 | |
| CUS-04 | Block or deactivate customers | Stop a customer from signing in, ordering and learning, with a recorded reason, and reverse it. | SP, AD | Should | R2 | CUS-03 | |
| CUS-05 | Customer segments | Rule-based segments (spend, last order, owned courses, province) used for targeting and reports. | AD | Could | R3+ | CUS-03 | |
| CUS-06 | Business (B2B) accounts | Company accounts with a tax code and several members, group price lists and invoice details by default. | CU, AD, AC | Could | R3+ | CUS-03, PAY-11, Q17 | |
| CUS-07 | Social login | Sign in with Google, Facebook or Zalo. | GU, CU | Could | R3+ | CUS-01 | |
| CUS-08 | Contact form and support inbox | A storefront contact form whose messages land in a back-office inbox with an assignee and a status. | GU, CU, SP | Should | R2 | PLT-07, CMS-01 | |
| CUS-09 | Support tickets linked to orders and courses | Customers open a request from an order or a course, staff reply, and each ticket has a status and an assignee. | CU, SP | Could | R3+ | CUS-08 | |
| CUS-10 | Personal data rights | Customers download their data and request account deletion. Staff process the request with anonymisation where records must be kept. | CU, AD | Should | R2 | CUS-01, Q13 | |
| CUS-11 | Marketing consent and newsletter sign-up | Opt in or out of marketing at registration, in the account and in the footer, with a consent record. | GU, CU | Could | R3+ | CUS-01, ADM-10 | |

## Payments (PAY)

Payment methods, refunds and reconciliation. This domain also covers tax and invoicing.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| PAY-01 | Payment records and status | Each order has payment records (provider, method, amount, status). Paid, unpaid and failed payments are visible to staff and drive order fulfilment. | SP, AC | Must | MVP | SF-05 | |
| PAY-02 | Online payment gateway (first provider) | Pay at checkout through the configured gateway (cards, QR, e-wallet). The payment is confirmed by verified webhook, failed and abandoned payments are handled, and replays never confirm twice. | CU | Must | MVP | PAY-01, PLT-09, Q3 | |
| PAY-03 | Cash on delivery | COD for orders that contain only physical items, with staff marking the cash as collected. | CU, SP | Should | R2 | PAY-01, PLT-16, Q4 | |
| PAY-04 | Bank transfer with VietQR | Show a VietQR code with the order reference. Staff confirm receipt, or a bank feed confirms it later. | CU, AC | Should | R2 | PAY-01 | |
| PAY-05 | Second payment provider | Add a second gateway or e-wallet as another provider in the registry. | OP, CU | Could | R3+ | PAY-02 | |
| PAY-06 | Refunds | Full and partial refunds, through the gateway or recorded manually (COD, bank transfer), linked to cancellations, returns and access revocation. | SP, AC | Should | R2 | PAY-02 | |
| PAY-07 | Payment transaction log | Every payment attempt, webhook event and status change, for investigation. | AC, SP | Should | R2 | PAY-02 | |
| PAY-08 | Gateway settlement reconciliation | Import settlement reports, match them to payments and refunds, and flag mismatches. | AC | Could | R3+ | PAY-07 | |
| PAY-09 | COD remittance reconciliation | Match the carrier's COD payouts to delivered orders, and track outstanding COD per carrier. | AC | Should | R3+ | PAY-03, SHP-05 | |
| PAY-10 | Tax configuration | VAT rates per tax class (physical goods and education services may differ), VAT-inclusive or VAT-exclusive pricing, and the VAT breakdown on orders. | AC, AD | Should | R2 | PLT-02, Q6 | |
| PAY-11 | Company invoice request at checkout | Customers request a VAT invoice by giving the company name, tax code, address and invoice email. | CU | Should | R2 | SF-05 | |
| PAY-12 | VAT e-invoice issuance | Issue, cancel and adjust e-invoices through the chosen provider when an order is paid or delivered. | AC | Should | R2 | PAY-10, PAY-11, Q6 | |

## Warehouse / Inventory (INV)

Applies only to physical items, and only when the Warehouse module is on.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| INV-01 | Stock levels | On-hand, reserved and available quantity per SKU in a single default warehouse, with storefront availability. | AD, WH | Must | MVP | CAT-01 | |
| INV-02 | Stock adjustments and movement history | Manual adjustments with a reason. Every stock change (reservation, sale, cancellation, adjustment) is recorded as a movement that can be audited. | WH, AD | Must | MVP | INV-01 | |
| INV-03 | Stock reservation with expiry | Placing an order reserves stock. The reservation becomes a sale when the payment is confirmed, and is released when the payment fails or expires, or the order is cancelled. | (system), SP | Must | MVP | INV-02 | |
| INV-04 | Multiple warehouses | Create warehouses, keep stock per warehouse, and aggregate availability for the storefront. | AD, WH | Should | R3+ | INV-02, Q16 | |
| INV-05 | Low-stock alerts and reorder points | A threshold per SKU, a low-stock list and an alert to warehouse staff. | WH | Should | R2 | INV-01 | |
| INV-06 | Goods receiving | Record inbound receipts (supplier, quantities, unit cost) that increase stock through movements. | WH | Should | R2 | INV-02 | |
| INV-07 | Suppliers and purchase orders | Supplier records and purchase orders, received fully or partially. | WH, AC | Could | R3+ | INV-06 | |
| INV-08 | Stock transfers | Move stock between warehouses with an in-transit state. | WH | Should | R3+ | INV-04 | |
| INV-09 | Order allocation rules | Choose the fulfilling warehouse by priority, stock or proximity, with a manual override. | SP, WH | Should | R3+ | INV-04 | |
| INV-10 | Pick lists | Pick lists that batch the confirmed physical lines. | WH | Should | R2 | ORD-02 | |
| INV-11 | Packing and hand-over | Verify the picked items, record weight and dimensions, print a packing slip, and mark the hand-over to the carrier. | WH | Should | R2 | INV-10 | |
| INV-12 | Stocktake | Count sessions, variance review, and posting of the approved adjustments. | WH, AD | Could | R3+ | INV-02 | |
| INV-13 | Barcode support | SKU barcodes, label printing, and scanning in receiving, picking and packing. | WH | Could | R3+ | INV-06, INV-11 | |
| INV-14 | Batch, lot and expiry tracking | Track stock by lot and expiry date, and pick the earliest-expiring stock first. | WH | Could | R3+ | INV-06, Q9 | |
| INV-15 | Inventory cost and valuation | Weighted average cost per SKU from receipts, and the stock value at any date. | AC | Could | R3+ | INV-06 | |

## Shipping (SHP)

Applies only to physical items, and only when the Shipping module is on.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| SHP-01 | Flat shipping fee | One store-wide fee with an optional free-shipping threshold, applied when the cart contains physical items. | AD | Must | MVP | PLT-02, Q5 | |
| SHP-02 | Structured Vietnamese addresses | Province and ward selection on the current administrative units, with phone validation. | CU, SP | Should | R2 | SF-05, Q14 | |
| SHP-03 | Shipping zones and rates | Fees by province or zone and by weight band, with a free-shipping threshold per zone. | AD | Should | R2 | SHP-02 | |
| SHP-04 | Carrier integration (first carrier) | Create a shipment with the chosen carrier from an order, get the tracking number and label, and pass on any COD amount. | WH, SP | Should | R2 | INV-11, SHP-02, PLT-10, Q5 | |
| SHP-05 | Shipment tracking | Carrier status updates change the shipment and line status, and customers get a tracking link. | CU, SP | Should | R2 | SHP-04 | |
| SHP-06 | Failed delivery and return-to-sender | Handle failed attempts and refused parcels, and restock returned parcels. | SP, WH | Should | R3+ | SHP-05 | |
| SHP-07 | Live carrier rates at checkout | Quote the shipping fee from the carrier's rate API. | CU | Could | R3+ | SHP-04 | |
| SHP-08 | Multiple shipping methods | Standard, express or same-day options with their own fees and delivery estimates. | CU, AD | Could | R3+ | SHP-03 | |
| SHP-09 | Second carrier and carrier selection | Add a second carrier, and choose a carrier per order by rule or manually. | SP, AD | Could | R3+ | SHP-04 | |
| SHP-10 | Store pickup | Collect the order at a store or warehouse, with a pickup code. | CU, WH | Could | R3+ | INV-04 | |

## Promotions (PRM)

Shared across all product types.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| PRM-01 | Coupon codes | Percentage or fixed codes with a minimum order, validity dates, usage limits, and an optional restriction to product types, categories or products. | CU, AD | Should | R2 | SF-05 | |
| PRM-02 | Automatic cart promotions | Rule-based discounts without a code (spend X and get Y off, buy X and get Y, free gift). | CU, AD | Could | R3+ | PRM-01 | |
| PRM-03 | Shipping promotions | Free or discounted shipping by code or by rule. | CU, AD | Could | R3+ | PRM-01, SHP-03 | |
| PRM-04 | Flash sales | Time-boxed sale prices with quantity caps and a countdown. | CU, AD | Could | R3+ | CAT-07 | |
| PRM-05 | Targeted promotions and code batches | Restrict promotions to customer segments, and generate batches of single-use codes. | AD | Could | R3+ | PRM-01, CUS-05 | |
| PRM-06 | Gift cards and store credit | Sell and redeem gift cards, and issue store credit, usable at checkout. | CU, SP | Could | R3+ | PAY-01 | |
| PRM-07 | Loyalty points | Earn points on fulfilled orders and redeem them at checkout. | CU | Could | R3+ | ORD-02 | |
| PRM-08 | Abandoned cart reminders | Remind consenting signed-in customers about carts they left, optionally with a coupon. | CU | Could | R3+ | ADM-05, CUS-11 | |

## Reporting (RPT)

Learning and assessment reports are LRN-12 and ASM-12.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| RPT-01 | Back-office dashboard | Today's orders and revenue, orders waiting for fulfilment, new enrollments, grading backlog and low stock. Widgets follow the enabled modules. | AD, SP | Should | R2 | ORD-02, PLT-01 | |
| RPT-02 | Sales report | Revenue, orders and average order value by period, product, product type and category, with export. | AD, AC | Should | R2 | ORD-02 | |
| RPT-03 | Payments and refunds report | Amounts collected by method, refunds and outstanding amounts, for the accounting close. | AC | Should | R2 | PAY-06 | |
| RPT-04 | Inventory report | Stock on hand and its value, movements per period, and slow-moving SKUs. | WH, AC | Could | R3+ | INV-15 | |
| RPT-05 | Customer report | New and returning customers, repeat purchase rate, and top customers. | AD | Could | R3+ | CUS-03 | |
| RPT-06 | Promotion performance | Usage, discount cost and attributed revenue per promotion. | AD | Could | R3+ | PRM-01 | |
| RPT-07 | Fulfilment and delivery report | Time to ship, delivery time, and failed or refused COD rates by carrier and province. | AD, SP | Could | R3+ | SHP-05 | |
| RPT-08 | Tax report | VAT output per period and the list of issued e-invoices. | AC | Could | R3+ | PAY-12 | |

## Administration (ADM)

Back-office access, staff, notifications, compliance and data export.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| ADM-01 | Back-office access | A protected back office for admins, and a way for the operator to create the first admin of a deployment without editing the database. | OP, AD | Must | MVP | none | |
| ADM-02 | Staff accounts | Invite, deactivate and reactivate staff accounts, kept separate from customer accounts. | AD | Must | R2 | ADM-01 | |
| ADM-03 | Audit log | Who changed what and when, for products, prices, courses, questions, grades, orders, stock, payments, settings and staff. | AD | Should | R2 | ADM-02 | |
| ADM-04 | Order confirmation and access email | Exactly one email per paid order, in the customer's language, with the order summary and links to any purchased courses. | CU | Must | MVP | PAY-02, LRN-05 | |
| ADM-05 | Lifecycle emails | Emails for shipped, delivered and cancelled orders, refunds, return decisions, access expiry, live-session reminders and graded results. | CU | Should | R2 | ADM-04 | |
| ADM-06 | SMS and Zalo notifications | Key notifications by SMS or Zalo (ZNS) as well as by email. | CU | Could | R3+ | ADM-05, Q12 | |
| ADM-07 | Notification templates | Edit the subject and body of each notification per event and language, with branding and a preview. | ED, AD | Could | R3+ | ADM-05, PLT-03 | |
| ADM-08 | Staff alerts | Alert staff about new orders, low stock, failed payments, returns and grading backlog. | SP, WH, IN | Could | R3+ | PLT-07 | |
| ADM-09 | Staff two-factor authentication | Require a second factor for back-office sign-in, which can be enforced per role. | AD | Should | R2 | ADM-02 | |
| ADM-10 | Cookie consent and terms acceptance | A cookie consent banner with a consent record, and acceptance of the terms at checkout. | GU, CU | Should | R2 | CMS-01 | |
| ADM-11 | Bot and abuse protection | Protect registration, sign-in, checkout, contact forms and test attempts against bots and brute force. | GU, CU | Should | R2 | CUS-01 | |
| ADM-12 | Export centre | Filtered CSV/Excel exports of orders, customers, enrollments, results, stock and payments, delivered as downloads when ready. | AD, AC | Should | R2 | PLT-07 | |

## Integrations (INT)

Payment, carrier, e-invoice and video providers are covered in their own domains (PAY-02, SHP-04, PAY-12, LRN-03).

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| INT-01 | Analytics and ad pixels | GA4, Meta and TikTok pixels with e-commerce events, gated by cookie consent. | AD | Should | R2 | ADM-10 | |
| INT-02 | Product feeds | Product feeds for Google Merchant Center and the Facebook/TikTok catalogues. | AD | Could | R3+ | CMS-05 | |
| INT-03 | Marketplace product and stock sync | Publish physical products to the first marketplace (Shopee, Lazada or TikTok Shop) and keep its stock in sync. | AD, WH | Could | R3+ | INV-02, Q18 | |
| INT-04 | Marketplace order import | Import marketplace orders so that they are fulfilled and counted in stock. | SP, WH | Could | R3+ | INT-03, ORD-05 | |
| INT-05 | Accounting software export | Export sales, payments, invoices and stock values to the chosen accounting software (for example MISA). | AC | Could | R3+ | PAY-12, Q19 | |
| INT-06 | Chat widgets | Messenger, Zalo OA or live-chat widget on the storefront. | GU, CU, SP | Could | R3+ | PLT-01 | |
| INT-07 | Email marketing sync | Sync consenting customers and their segments to an email marketing platform. | AD | Could | R3+ | CUS-11, CUS-05 | |
| INT-08 | Public API and webhooks | An authenticated API and outbound webhooks (order paid, enrollment created, stock changed). | OP, AD | Could | R3+ | PLT-07 | |

## Proposed release roadmap

### MVP: "One generic core, two product types, end to end"
**Goal**: an operator sets up a branded client store with modules switched on or off. An admin creates a physical product and a course that contains a quiz. A signed-in customer buys both in one order through the online gateway. The physical line is reserved, shipped and delivered. The course line creates an enrollment, the learner studies the lessons, passes the quiz, and the course becomes complete. The same deployment also runs as "courses only", with Warehouse and Shipping switched off.

**Includes (39)**:
- Platform: PLT-01, PLT-02, PLT-03, PLT-05, PLT-09, PLT-12, PLT-15, PLT-16
- Admin: ADM-01, ADM-04
- Catalog: CAT-01, CAT-02, CAT-03
- CMS: CMS-01, CMS-03
- Customers: CUS-01
- Storefront: SF-01, SF-02, SF-03, SF-04, SF-05
- Payments: PAY-01, PAY-02
- Orders: ORD-01, ORD-02, ORD-03
- Inventory and shipping: INV-01, INV-02, INV-03, SHP-01
- Learning: LRN-01, LRN-02, LRN-03, LRN-05, LRN-06
- Assessment: ASM-01, ASM-06, ASM-07, ASM-08

The delivery order and internal milestones are in `backlog.md`. This MVP is large (39 features), and the milestones give demo points along the way. If it needs to shrink, the first cuts are SF-01 (the listing page can serve as home), CMS-03 (a fixed menu) and LRN-03 (text and file lessons only until video hosting is decided). Cutting these weakens the demo but not the proof.

**Releasable when**: every MVP item has a passed `qa-report.md`, the questions marked "MVP" below are answered, and two staging runs pass: (a) a mixed store, with a physical product and a course with a quiz bought in one order and fulfilled end to end; (b) a courses-only store with Warehouse and Shipping switched off.

### R2: "Run a real client in production"
**Goal**: staff roles and instructors, COD and bank transfer, carrier fulfilment, VAT invoicing, returns and refunds, standalone paid tests, richer learning and assessment, and basic growth tools. R2 is deliberately over-proposed (74 items) so that the product owner can cut it. Suggested themes, in priority order:
1. **Team and control**: ADM-02, PLT-07, ADM-03, ADM-09, ADM-11, ADM-12, PLT-13.
2. **Payments and finance**: PAY-03, PAY-04, PAY-06, PAY-07, PAY-10, PAY-11, PAY-12, RPT-03.
3. **Learning depth**: LRN-04, LRN-07, LRN-08, LRN-09, LRN-10, LRN-11, LRN-12, LRN-13.
4. **Assessment depth and paid tests**: ASM-02, ASM-03, ASM-04, ASM-05, ASM-09, ASM-10, ASM-11, ASM-12, ASM-13.
5. **Physical fulfilment**: INV-05, INV-06, INV-10, INV-11, SHP-02, SHP-03, SHP-04, SHP-05, PLT-10, ORD-08, ORD-09, ORD-12.
6. **Operations and customer care**: ORD-04, ORD-05, CUS-02, CUS-03, CUS-04, CUS-08, CUS-10, ADM-05, PLT-11.
7. **Discovery, conversion and content**: SF-06, SF-07, SF-08, SF-09, SF-10, CAT-04, CAT-05, CAT-07, CAT-09, CAT-11, CAT-12, PRM-01, PLT-04, PLT-17, CMS-02, CMS-05, CMS-06, ADM-10, INT-01, RPT-01, RPT-02.

### R3: "Scale and differentiate" (the Should items in R3+)
PLT-18, INV-04, INV-08, INV-09, PAY-09, SHP-06, ORD-06, CAT-08, CMS-04, ASM-14. These cover bundles, multiple warehouses, COD remittance reconciliation, failed deliveries, merchandising and scheduled exams. INV-04, INV-08 and INV-09 move into R2 if a client has several warehouses at launch (Q16).

### Later (the Could items in R3+)
Subscriptions and memberships, corporate seats, learning paths, SCORM, proctoring, advanced promotions and loyalty, marketplaces and accounting integrations, B2B, SMS/Zalo, advanced inventory and advanced reports.

## Documentation plan (pending approval)

Nothing below starts until the product owner has marked the Decision column. Then, in this order:

| # | Document | Owner | Path (proposed) | Why at this point |
|---|---|---|---|---|
| 1 | Approved vision and catalogue; MVP backlog in delivery order; first sprint plan | product-manager | `docs/product/` | Fixes the scope |
| 2 | **Platform architecture**: module system and toggles, the product type and fulfilment model (how types plug into checkout, orders, payments and promotions; mixed orders), and tenancy. Recorded as ADRs: **tenancy (single-tenant per client vs multi-tenant)**, **product types and fulfilment strategy**, **module toggles and provider registry** | tech-architect | `docs/architecture/platform.md`, `docs/architecture/adr/` | Every MVP feature is built on these three decisions. Changing them later means rework everywhere |
| 3 | **Domain model and bounded contexts**: the 15 domains, their entities, ownership, and the events between them (for example order line paid → enrollment created) | tech-architect | `docs/architecture/domain-model.md` | Stops Catalog, Learning, Assessment, Inventory, Orders and Payments from overlapping |
| 4 | **Role and permission matrix**: actor × capability × module, per release, including operator vs store admin | product-manager drafts, tech-architect reviews | `docs/product/roles-permissions.md` | Needed by ADM-01 now, and by PLT-07 and every back-office feature |
| 5 | **State machines**: order and order line, payment, stock (movement and reservation), enrollment, exam attempt. Shipment and return follow in R2 | tech-architect, with the business analyst | `docs/architecture/state-machines.md` | Orders, payments and stock must be idempotent and transactional (`AGENTS.md`). Enrollment and attempt rules (timer, single active attempt) are shared across features |
| 6 | **Integration and cross-cutting ADRs**: money and currency, localisation, file and video storage/hosting, email provider, first payment gateway. Later: search, certificates (PDF), carrier, e-invoice provider | tech-architect | `docs/architecture/adr/` | Each one is a precondition for specific MVP features (see the questions below) |
| 7 | **Non-functional baseline**: performance targets, availability, security, privacy and data retention, video content protection, exam integrity | tech-architect, with the product-manager | `docs/architecture/nfr.md` | Shared targets for the business analyst and QA |
| 8 | **Client onboarding guide**: how the operator sets up a new client deployment (modules, branding, providers, demo data) | product-manager, with the tech-architect | `docs/product/client-onboarding.md` | Captures the "configure quickly for a new client" promise. Drafted alongside PLT-01, PLT-03 and PLT-12 |
| 9 | **Per-feature requirements**, in MVP delivery order (`/feature …`, starting with ADM-01) | business-analyst | `docs/features/F-NNN-<slug>/` | The delivery workflow proper |

Items 2–8 should be short, living documents. Only the MVP-relevant parts are needed before the first `/feature`. The rest is filled in as R2 is planned.

## Assumptions & open questions

"Blocks" names the features whose requirements (G1) cannot be approved without an answer, or "MVP" when the answer is needed before the MVP can be released. "Assumed for now" is what the team uses until the product owner answers.

### Platform and business model

| # | Question | Assumed for now / recommendation | Blocks |
|---|---|---|---|
| Q1 | **Market and currency.** Is Vietnam the first market, with VND? Must one deployment support a different currency for other clients? | Vietnam, VND, shown without decimals. The currency is a per-deployment setting, with a single currency per deployment. | MVP (PLT-02, CAT-01). Flag for tech-architect: the currency's minor unit. |
| Q2 | **Tenancy.** Single-tenant per client (one deployment and one database each) or multi-tenant SaaS (one deployment, many stores)? | **Recommendation: single-tenant per client** (D9). Revisit multi-tenant only if the business model becomes many small self-service stores. | MVP (it is the first platform ADR and shapes PLT-01, PLT-02, PLT-09, ADM-01) |
| Q25 | **First client and verticals.** Who is the first client, and which modules and product types do they need at launch? | A mixed store (physical items plus courses) to prove the generic core. | MVP scope. If the first client is courses-only, the physical type, stock and shipping items can move to R2. |
| Q17 | **B2C or B2B as well?** Are there company accounts, corporate course seats, or invoices on account? | B2C only at first. | CUS-06, LRN-15, PAY-11 |
| Q18 | **Sales channels.** Do orders also come from social chat or from marketplaces (Shopee, Lazada, TikTok Shop)? Are there physical stores or a POS? | Website plus orders taken by staff (ORD-05). No marketplaces or POS. | ORD-05, INT-03, INT-04, SHP-10 |
| Q19 | **Existing client systems.** Do clients use accounting or ERP software (for example MISA) that must be fed? | None at first. | INT-05 |
| Q20 | **Scale per client.** Expected orders per day, learners, simultaneous exam takers and SKUs, and peak events (flash sales, exam days)? | Under 100 orders a day, under 5,000 learners, and under 500 simultaneous exam takers per client in year one. | Non-functional baseline, ASM-08, ASM-14 |

### Commerce

| # | Question | Assumed for now | Blocks |
|---|---|---|---|
| Q3 | **First payment gateway.** Which provider for the MVP (VNPay, MoMo, ZaloPay, PayOS, Stripe…), with which methods, and is a merchant contract or sandbox available? Is the gateway contract per client? | A Vietnamese gateway that covers domestic cards and QR, chosen by the product owner on commercial terms. The tech-architect confirms the fit. | **MVP** (PAY-02, PLT-09) |
| Q4 | **COD.** Is COD acceptable as an R2 item (D2), or does the first physical-goods client need it at launch? | R2. | PAY-03. If it is needed at launch, it moves into the MVP. |
| Q5 | **Shipping.** Flat fee, or fees by zone? Which carriers (GHN, GHTK, Viettel Post, J&T, own riders)? | A flat fee, with shipments booked manually in the carrier portal at launch. | MVP (SHP-01), SHP-04 |
| Q6 | **Tax and e-invoices.** Are prices VAT-inclusive? Which VAT rates apply to physical goods and to education and training services? Which e-invoice provider (VNPT, Viettel, MISA…), and is an invoice issued per order or on request? | VAT-inclusive prices, with e-invoices issued outside the system until R2. | PAY-10, PAY-12. Needs an accounting or legal answer. |
| Q8 | **Guest checkout.** Is it required (for physical items) at launch? | No (D3). | SF-09 |
| Q9 | **Physical product range.** Are variants, lots or expiry dates needed on day one? | Simple products only. | CAT-04, INV-14 |
| Q11 | **Cancellation, return and refund policy**, including refunds for courses and tests. Is there a refund window? Does a refund revoke access? Is a course that has been started still refundable? | Staff-only cancellation. A refund revokes access. Physical returns are handled offline until R2. | ORD-02, LRN-05, ORD-08, PAY-06 |
| Q14 | **Address format.** Free text, or structured province/ward (Vietnam's administrative units changed in 2025)? | Free text plus a required phone number in the MVP. | SF-05, SHP-02 |
| Q15 | **Stock policy.** Are backorders or pre-orders allowed? | No. | SF-04, INV-03 |
| Q16 | **Warehouses.** Do clients have one stock location or several? Is fulfilment in-house or done by a 3PL? | One in-house warehouse (D4). | INV-04, INV-08, INV-09, INV-10, INV-11 |

### Learning and assessment

| # | Question | Assumed for now | Blocks |
|---|---|---|---|
| Q21 | **Video hosting.** Self-hosted on object storage (S3 or compatible), Vimeo, Bunny Stream, or YouTube unlisted? How much protection against downloading and sharing is needed? | Not decided. Recommendation to discuss: a managed video host with signed or private playback. YouTube unlisted offers weak protection for paid content. | **MVP** (LRN-03). This is also an ADR for the tech-architect. |
| Q22 | **Certificates.** What format (PDF layout, fields, signature, QR verification)? Are there any legal or accreditation requirements? | A branded PDF with a public verification link. No accreditation. | LRN-13 |
| Q23 | **Essays at MVP.** Do essay questions and manual grading need to be in the MVP? | No. Objective auto-graded questions only (D5). | ASM-03, ASM-10. If yes, both move into the MVP. |
| Q24 | **Proctoring.** Do any exams carry official weight, so that they need proctoring (webcam, browser lockdown) beyond the basic integrity of ASM-08? | No. Basic integrity only. | ASM-17, ASM-14 |
| Q26 | **Account sharing.** Should the number of devices or concurrent sessions per learner be limited, to stop paid courses and tests being shared? | No limit in the MVP. Revisit with Q21. | LRN-06, ASM-08 (non-blocking) |
| Q27 | **Who authors courses?** Client staff only, or external instructors with their own logins? Is there revenue sharing with instructors? | Client staff in the MVP (D7). Instructor accounts in R2, with no revenue sharing (parking lot). | LRN-11 |

### Organisation, language and compliance

| # | Question | Assumed for now | Blocks |
|---|---|---|---|
| Q7 | **Languages.** Which storefront languages, and which is the default? What language is the back office in? Is content translated, or only the UI? | Vietnamese (default) and English, with UI translation only. The back office is in English. | MVP (PLT-05), PLT-06 |
| Q10 | **Back-office team per client at launch.** How many people, in which roles? Who is the operator (our team) and what can it do that a store admin cannot? | 1–3 full admins per client. The operator controls modules and providers. | ADM-01, PLT-01. PLT-07 moves into the MVP if limited roles are needed at launch. |
| Q12 | **Notification channels.** Email only, or SMS and Zalo ZNS too? Which email provider and sender domain per client? | Email only. The sender domain is per client. | MVP (ADM-04), ADM-06 |
| Q13 | **Legal and compliance.** Vietnamese e-commerce sites are generally expected to notify the Ministry of Industry and Trade, publish their policies, and comply with personal data rules (Decree 13/2023). Online education may have its own rules. Who owns this for each client? | Each client provides its policy texts. The legal process is handled outside the product. | MVP (CMS-01), CUS-10, ADM-10 |

## Parking lot (Won't have, this time)

Recorded so that they are not proposed again without new evidence:
- multi-currency within one deployment, international shipping, and several stores in one deployment (see Q1 and Q2);
- a marketplace for third-party sellers, and instructor revenue sharing and payouts;
- live order status over WebSockets (the former E7 "Real-time" epic). Reconsider as a small follow-up to ORD-03 or for exam windows (ASM-14);
- product Q&A, product comparison, recently viewed items, and search autocomplete;
- buy-now-pay-later, installments and saved cards;
- referral programmes, FAQ module, announcement bars and pop-ups, content preview workflows, and bulk product editing;
- phone OTP sign-in, course announcements, and video completion thresholds;
- POS and in-store sales; native mobile apps.
