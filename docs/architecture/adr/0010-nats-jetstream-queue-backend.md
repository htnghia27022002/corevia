# ADR-0010: NATS JetStream as the production queue backend

- Status: **accepted** for the choice of NATS JetStream as the production queue backend, decided by the product owner on 2026-12-03. **The design details (§1 to §9) and the verification items (B23 to B33) are proposed** and must be confirmed by the tech lead before the driver's feature reaches G2.
- Date: 2026-12-03
- Deciders: product owner (choice of backend), tech lead (design and verification)
- Supersedes: the queue-backend choices of ADR-0006 §3 and §4 (Laravel Cloud managed queues in Phase 1, Redis or SQS in Phase 2) and of ADR-0009 §7, the "Queue backend for production" table, and further point 1 (Amazon SQS standard queues in Phase 2, Cloud managed queues in Phase 1). ADR-0006, ADR-0008 and ADR-0009 carry "superseded by ADR-0010" notes.
- Keeps: every backend-neutral part of ADR-0009: lanes, the Core dispatcher, `tenancy.Job` limits, breakers, the critical class, the `core` / `core-tenant` split (still an open further point), the failed-job index and the console.
- Related: ADR-0005 (module queues), ADR-0006 (process roles, KEDA, Phase 1 and Phase 2), ADR-0008 (central database, `failed_jobs` on central, B10), ADR-0009 (per-tenant workers and queues, B12 to B21), F-001 architecture (D-10, D-17, §4.4, B22), `state-machines.md` §0.

## Context

The product owner chose NATS JetStream as the production queue backend on 2026-12-03. This ADR records that choice and designs how the platform uses it.

What the framework gives (installed docs, `go.laravel.com` v0.1.1):

| Fact | Source | Consequence |
|---|---|---|
| Built-in drivers are `database`, `redis`, `sqs`, `cloud`, `sync` and `discard`. There is **no NATS driver**. | `queues.md#drivers`, `go doc go.laravel.com/queue Driver` | We write and own a custom driver. |
| A custom driver implements `queue.Driver`: `Push(ctx, queue, payload, delay)`, `Reserve(ctx, queues)` (returns `nil, nil` when nothing is available, may long-poll, must return when `ctx` is cancelled) and `Clear(ctx, queue) (int64, error)`. | `go doc go.laravel.com/queue Driver`, `queues.md#writing-a-driver` | The driver only stores and leases opaque payloads. |
| Each reserved job is a `queue.Reserved`: `Queue()`, `Payload()`, `Attempts()`, `Renew(ctx)`, `Delete(ctx)`, `Release(ctx, delay)`. `Renew`, `Delete` and `Release` return `false` when the reservation lapsed and another worker claimed the job. | `go doc go.laravel.com/queue Reserved` | Ownership must be detectable (B25). |
| `Attempts()` "returns how many times this job has been reserved, starting at 1 … Releases, retries, and expired reservations each increment the count." `Release` returns the job "preserving its attempt count". | `go doc go.laravel.com/queue Reserved` | Maps onto JetStream's delivery count (§1.4, B24). |
| `queue.Lease` = 60 s, `queue.Heartbeat` = 15 s. "Reservations last for Lease and are renewed every Heartbeat while a job runs. When a reservation expires, the job becomes available again and the next reservation counts as a new attempt." | `go doc go.laravel.com/queue Lease`, `Heartbeat`, `Driver` | The consumer's ack wait equals `queue.Lease`. |
| Optional interfaces: `queue.BulkPusher` (`PushBulk`), `queue.Sizer` (`Sizes(ctx, queue) (Sizes, error)`, with `Pending`, `Delayed`, `Reserved`, `OldestPending`), and `queue.Failer` on reserved jobs. When `Failer` is implemented the worker skips the `failed_jobs` table. | `go doc go.laravel.com/queue BulkPusher`, `Sizer`, `Sizes`, `Failer` | The driver implements `BulkPusher` and `Sizer`, and **not** `Failer`, so failures land in `failed_jobs`. |
| The worker handles retries, timeouts, backoff and failed-job recording. `Tries`, `RetryFor`, `MaxErrors` are evaluated by the worker; `MaxErrors` counts live in the cache. | `queues.md#writing-a-driver`, `queues.md#job-options`, `queues.md#limiting-errors` | NATS must never decide that a job has failed (§1.6). |
| A driver is registered with `app.QueueConnection(name, queue.Connection{Driver, Queue})` in `Register`, or in `laravel.Options.QueueConnections`. A driver that implements `io.Closer` is closed at shutdown. `queue.Unavailable(err)` stands in for a backend that cannot be initialised. | `queues.md#writing-a-driver`, `packages.md`, `go doc go.laravel.com/queue Connection`, `Unavailable` | §1.1. |
| Driver values are shared by every dispatch and worker goroutine and must be safe for concurrent use; TCP drivers hold a reconnecting client. | `queues.md#writing-a-driver` (note) | One `nats.Conn` per process. |
| `queuetest.TestDriver(t, driver, options...)` checks priority, ordering, delays (2 s, polled for 4 s), attempts, releases, stale reservations, clearing, concurrency, `BulkPusher` and `Sizer`. `queuetest.Unordered()` relaxes per-queue FIFO. | `go doc go.laravel.com/queuetest TestDriver` | The driver's CI test (§7.5). |
| `queue:work [connection] --queue=a,b,c` drains queues in priority order; `--sleep` (default 3 s) is the idle poll interval. | `queues.md#worker-options` | `Reserve` walks the list in order (§1.3). |
| Failed jobs go to `failed_jobs` on `DB_QUEUE_FAILED_CONNECTION` for every driver except `cloud`; `queue.Retry` re-dispatches "onto its original connection and queue". | `queues.md#the-jobs-table`, `#failed-jobs`, `go doc go.laravel.com/queue Retry` | §4. |
| Batch records live "on your default database connection whichever queue driver runs the jobs". | `queues.md#the-batches-tables` | Batches stay on central (§5). |
| Inside `db.Transaction`, a dispatch is pushed after the outermost commit; if the push fails after the commit, the data stays committed and `db.Transaction` **reports** the error rather than returning it. | `queues.md#jobs-and-database-transactions`, `database.md#after-commit-work` | A NATS outage silently loses post-commit dispatches unless we add an outbox (§8.2). |
| Workflows "run on your existing queue workers and connections"; "each advance of a run is a queued job"; "the connection and queue you choose at the start apply for the run's whole life"; sleeps "are delayed queue jobs, so they need a queue connection that can delay jobs". | `workflows.md` (introduction, `#starting-runs`, `#sleeping`) | Workflows run on NATS too, and delays of **days** must work (§2). |
| Broadcast events are delivered through the queue (`BROADCAST_QUEUE_CONNECTION`, `BROADCAST_QUEUE`). | `broadcasting.md` | Broadcast jobs also run on NATS (§6). |
| SQS-specific behaviour (15-minute delay hops, FIFO groups, `DeduplicationID`, payload overflow to the cache) lives in the `sqs` driver. `OnGroup` and `DeduplicationID` are ignored by other drivers. | `queues.md#amazon-sqs`, `#fifo-queues`, `#large-payloads` | None of it carries over to a custom driver (§10). |

**NATS facts in this ADR are not verified in this session.** No web access was available while writing it. Every NATS behaviour this design depends on is stated as we understand it from the NATS documentation and is listed as a verification item (B23 to B33) with the page to check and a fallback. The spike (Action item 2) runs them against a real 3-node cluster before the driver's feature is designed in detail.

## Decision

### Overview

```
 request / job / scheduler / workflow advance
        │  tenancy.Dispatch / StartWorkflow (ADR-0009 §2.2): admission, lane, critical class
        │  queue name  <base>.t<tenantID>          e.g. commerce.t42, commerce-low.t42
        ▼
 queue.Dispatch → connection "nats" → support/natsq Driver.Push
        │  publish  q.commerce.t42   (Nats-Msg-Id, PubAck from an R3 stream)
        │  delay>0: schedule message s.commerce.t42.<msgid>  @at due time  → target q.commerce.t42   (B23)
        ▼
 ┌──────────── NATS JetStream cluster (3 nodes, R3 file streams, WorkQueue retention) ────────────┐
 │ stream Q_COMMERCE: q.commerce-high.>, q.commerce.>, q.commerce-low.>, s.commerce….>           │
 │ durable pull consumers (one per base queue): w-commerce-high, w-commerce, w-commerce-low      │
 │ streams Q_CORE, Q_CORE_TENANT, Q_CMS, Q_LEARNING, Q_ASSESSMENT, Q_BROADCASTS, Q_LANE_<L>…     │
 └───────────────────────────────────────────────────────────────────────────────────────────────┘
        ▲ Fetch(1) in priority order        AckProgress every 15 s   Ack / NakWithDelay
        │
 worker-commerce: ./app queue:work nats --queue=commerce-high,commerce,commerce-low
        └─ framework worker: Tries / RetryFor / MaxErrors / Timeout / failed_jobs (central)
           └─ tenancy.Job middleware (ADR-0009 §2.4) → tenancy.Run → Handle
```

Seven rules carry the design:
1. **The framework decides; NATS stores and leases.** `MaxDeliver` is unlimited, there is no consumer `BackOff`, and the driver never terminates a message by itself. Failures go to `failed_jobs`.
2. **One durable pull consumer per base queue**, on a stream per module (and one per pooled or dedicated lane), with WorkQueue retention.
3. **The tenant is in the subject.** The dispatcher appends `.t<id>` to the queue name; the driver maps `<base>.t<id>` to the subject `q.<base>.t<id>`. Module code never sees it.
4. **Delays use JetStream message scheduling** if the pinned server version supports it on our stream layout (B23). Otherwise a central delay table plus a mover inside the worker processes.
5. **Fairness stays in ADR-0009's caps.** Tenant subjects make per-tenant backlog counts exact and per-tenant purge possible; per-tenant consumers are deferred (§3).
6. **NATS is a shared single point of failure**, so it runs as a 3-node R3 cluster, and critical jobs go through a transactional outbox in the tenant database (§8).
7. **Local development and app tests do not need NATS.** Dev keeps the `database` driver; tests keep `queuetest` fakes and the `sync` connection. Only the driver's own tests run against a real `nats-server`.

### 1. The driver: `support/natsq`, registered as connection `nats`

#### 1.1 Package and registration

- Package `support/natsq` (the skill's place for custom drivers, `writing-laravel-go-apps` "Where things live"). It depends on the official Go client `github.com/nats-io/nats.go` and its `jetstream` package, a new direct dependency (version pinned with the server, B33).
- Registered in `bootstrap/app.go` `Register`: `app.QueueConnection("nats", queue.Connection{Driver: natsq.New(...), Queue: "default"})` (`queues.md#writing-a-driver`). Settings come from `app.Env()`: `NATS_URL` (comma-separated seed URLs), `NATS_CREDS` (path to a `.creds` file mounted from the secret store), `NATS_TLS_CA`, `NATS_PUBLISH_TIMEOUT` (default 2 s), `NATS_QUEUE_BLOCK_FOR` (default 2 s), `NATS_STREAM_PREFIX` (default `Q_`, so preview and staging can share a cluster with a different prefix).
- If the client cannot connect at startup, the connection is registered as `queue.Unavailable(err)` (`go doc go.laravel.com/queue Unavailable`): web processes still start and serve pages that do not dispatch, and dispatches fail with the error. `natsq.Driver` implements `io.Closer` so the connection drains at shutdown (`go doc go.laravel.com/queue Connection`).
- `QUEUE_CONNECTION=nats` in staging and production. `QUEUE_CONNECTION=database` locally and in CI, unchanged. Every name below is per environment through `NATS_STREAM_PREFIX`.
- The driver is safe for concurrent use: one `nats.Conn` per process (it multiplexes), a `jetstream.JetStream` handle, and a small map of consumer handles behind a mutex.

#### 1.2 Queue names, subjects, streams and consumers

**Queue names.** A *base queue* is the name a worker serves and a job defaults to: `commerce`, `commerce-high`, `commerce-low`, `core-tenant`, lane queues `commerce-high-t42` (ADR-0009 §2.1). A *tenant queue* is `<base>.t<tenantID>`: the base queue plus a tenant token, chosen by the dispatcher.

| Queue name passed to the driver | Subject |
|---|---|
| `commerce.t42` (tenant work, from the dispatcher) | `q.commerce.t42` |
| `commerce` (no tenant: queued listeners, broadcasts, mail queued outside the dispatcher, control-plane jobs on `core`) | `q.commerce._` |
| Delayed push to `commerce.t42` | `s.commerce.t42.<msgid>` (schedule message, §2) |

- Base queue names use `[a-z0-9-]` only. `.` separates the tenant token and must not appear in a base name; `*`, `>` and whitespace are illegal in NATS subject tokens. A guard checks every `JobOptions().Queue` and `WorkflowOptions().Queue` against this rule.
- The tenant token is `t<id>`, the numeric tenant ID, never the slug, so subjects carry no personal or business data.

**Streams.** One stream per module on the shared lane, plus one stream per pooled or dedicated lane:

| Stream | Subjects |
|---|---|
| `Q_CORE` | `q.core-high.>`, `q.core.>`, `s.core-high.>`, `s.core.>` |
| `Q_CORE_TENANT` | the same for `core-tenant-high`, `core-tenant`, `core-tenant-low` |
| `Q_COMMERCE`, `Q_CMS`, `Q_LEARNING`, `Q_ASSESSMENT` (later `Q_CRM`, `Q_TMS`, `Q_TICKETING`) | the same for `<module>-high`, `<module>`, `<module>-low` |
| `Q_BROADCASTS` | `q.broadcasts.>`, `s.broadcasts.>` |
| `Q_LANE_<L>` (pooled `p<n>` or dedicated `t<id>`) | the lane's queues, for example `q.commerce-high-t42.>`, `q.commerce-t42.>`, `q.commerce-low-t42.>`, `s.…` |

Why a stream per module, not one stream or one per queue:
- a stream is the unit of storage limits, placement and Raft leadership. One per module spreads leaders over the three nodes and makes a module's flood fill **its own** `MaxBytes`, never the control plane's (`Q_CORE` is separate, which keeps ADR-0009 D24 rule 2 true at the storage level);
- one per queue would triple the streams for no isolation gain, because the three queues of a module are served by the same worker deployment;
- a dedicated lane gets its own stream so it can be placed on dedicated nodes with placement tags later (COR-33), and retired by deleting one stream.

Stream settings (proposed, B23 and B33 check them): retention **WorkQueue** (a message is removed once acknowledged); storage **file**; **replicas 3**; `MaxBytes` per stream from capacity planning, with discard policy **new** (a full stream refuses the publish, so the dispatcher sees an error instead of the oldest jobs being silently deleted); `MaxMsgSize` = the server's `max_payload`; `Duplicates` window 2 minutes; `AllowMsgSchedules` true if B23 passes; `DenyDelete` and `DenyPurge` false (purge is needed for `Clear`).

**Consumers.** One durable pull consumer per base queue, named `w-<base>`, with filter `q.<base>.>`:
- `AckPolicy` explicit; `AckWait` = `queue.Lease` (60 s); `MaxDeliver` = -1 (unlimited); no `BackOff`; `DeliverPolicy` all; `MaxAckPending` sized above the base queue's total worker concurrency plus the released-with-delay backlog (B26); `MaxWaiting` above the number of worker goroutines that may long-poll.
- Consumers are created by infrastructure-as-code with their stream, not lazily by the driver, so a typo in a queue name fails loudly. The driver checks at startup that a consumer exists for every queue in the `--queue` list and exits with a clear error otherwise.
- WorkQueue streams refuse overlapping consumer filters, so `w-commerce` (`q.commerce.>`) and `w-commerce-low` (`q.commerce-low.>`) are disjoint by construction. No other consumer may be added on these streams (monitoring reads stream and consumer info instead).

#### 1.3 Method mapping

| Framework method | JetStream operation | Notes |
|---|---|---|
| `Push(ctx, queue, payload, 0)` | `js.Publish(ctx, subject(queue), payload, WithMsgID(id))`, waiting for the PubAck | The PubAck means the message is stored on a quorum of the R3 stream before `Dispatch` returns. `id` is a random ID generated **once per `Push` call** and reused if the driver retries the publish after a timeout, so a publish whose ack was lost is deduplicated inside the 2-minute window. Bounded by `NATS_PUBLISH_TIMEOUT` and `ctx`. |
| `Push(ctx, queue, payload, d > 0)` | A schedule message (§2) | Or the delay table (§2.3) if B23 fails. |
| `PushBulk(ctx, queue, payloads)` (`queue.BulkPusher`) | Async publishes, then wait for every PubAck | Matches the documented contract: "if an error occurs partway through, earlier payloads may already be stored". JetStream atomic batch publish is not needed. |
| `Reserve(ctx, queues)` | For each queue in order: `consumer(w-<base>).Fetch(1, no wait)`. The first message wins. If all are empty and the list has **one** queue, a single fetch long-polls for up to `NATS_QUEUE_BLOCK_FOR`; otherwise return `nil, nil` and the worker sleeps `--sleep` | Priority order is honoured exactly as `queues.md#worker-options` describes. Long-polling several queues at once would deliver from a lower queue while a higher one fills, and a message fetched but not used must be `Nak`ed, which costs an attempt. Production workers run with `--sleep=1`. If `ctx` is cancelled after a fetch returned a message, the driver `Nak`s it at once. |
| `Reserved.Queue()` | The **tenant queue** name rebuilt from the subject: `q.commerce.t42` → `commerce.t42`, `q.commerce._` → `commerce` | So `failed_jobs.queue` keeps the tenant, and `queue.Retry` pushes back onto the same tenant subject (§4). |
| `Reserved.Payload()` | Message data | |
| `Reserved.Attempts()` | `msg.Metadata().NumDelivered` | §1.4, B24. |
| `Reserved.Renew(ctx)` | `msg.InProgress()` (the "+WPI" ack), which resets the ack-wait timer to `AckWait` = `queue.Lease` | Called every `queue.Heartbeat` (15 s), four times per lease. `InProgress` has no server confirmation; ownership is checked on `Delete` and `Release` (B25). |
| `Reserved.Delete(ctx)` | `msg.DoubleAck(ctx)` (an ack that waits for the server's confirmation). WorkQueue retention then removes the message. | Used by the worker for success, `queue.Delete()`, and after a permanent failure has been recorded in `failed_jobs`. Returns `false` when the server reports the ack as stale or the message as gone (B25). `Term` is not used: the driver cannot tell the cause, and an ack already removes the message. |
| `Reserved.Release(ctx, d)` | `msg.NakWithDelay(d)` (`d = 0` → `msg.Nak()`) | The same message is redelivered after `d` with `NumDelivered + 1`, matching "the next reservation counts as a new attempt". Used by backoff, `queue.Release`, ADR-0009's slot and rate-limit releases (5 to 15 s) and breaker releases (up to 15 minutes). Long delays: B26. |
| `Clear(ctx, queue)` | Stream purge with subject filter: `q.<base>.>` and `s.<base>.>` for a base queue, `q.<base>.t<id>` and `s.<base>.t<id>.>` for a tenant queue; returns the purged count | `queue:clear nats --queue=commerce` (`queues.md#failed-jobs`). Purging one tenant's subject is used by tenant purge (ADR-0008 §6.3) and by operators. B27. |
| `Sizes(ctx, queue)` (`queue.Sizer`) | Base queue: consumer info `NumPending` → `Pending`; `NumAckPending` → `Reserved`; scheduled-message count on `s.<base>.>` → `Delayed`; `OldestPending` zero (documented as allowed when not tracked). Tenant queue: stream info with subject filter `q.<base>.t<id>` → message count as `Pending`, scheduled count as `Delayed`, `Reserved` 0 | `NumAckPending` also counts messages waiting out a `NakWithDelay`, so `Reserved` includes released jobs. The console labels it "running or waiting to retry". Replaces ADR-0009 B14, which asked whether `sqs` and `cloud` implement `Sizer`. |
| `Failer` | **Not implemented** | So the worker records permanent failures in `failed_jobs` (§4). |

#### 1.4 Attempts against the framework's semantics

- The framework counts an attempt per **reservation**: a first run, every release, every retry after an error (which the worker performs as a release with the backoff delay) and every expired lease (`go doc go.laravel.com/queue Reserved`).
- JetStream's `NumDelivered` counts deliveries of one message by one consumer: the first delivery, every redelivery after `Nak` / `NakWithDelay`, and every redelivery after `AckWait` expires. `InProgress` does not count. That is the same set of events (B24).
- `queue.Retry` publishes a **new** message (new ID), so its count restarts at 1, which matches "retried jobs are pushed back … with a fresh attempt count" (`queues.md#failed-jobs`).
- Two edges, both acceptable:
  - a message fetched while the worker is shutting down is `Nak`ed and its next delivery counts one more attempt;
  - if a consumer is ever deleted and recreated (a configuration change by IaC), delivery counts of the messages still in the stream restart at 1. Tenant jobs are bounded by `RetryFor` (the dispatch time is in the payload, `queues.md#job-options`) and `MaxErrors` (cache), which ADR-0009 §2.4 already requires, so no job retries forever. The runbook says: never recreate a consumer while its queue has a backlog; change consumers in place.
- **Fallback if B24 fails** (for example if a `NakWithDelay` redelivery is not counted): the driver keeps its own count in a header. `Release` then publishes a copy with `Laravel-Attempts: n` and the delay, and acks the original. That makes `Release` a delayed push, so it depends on §2 as well.

#### 1.5 Lease, ack wait and heartbeat

| Framework | JetStream | Value |
|---|---|---|
| `queue.Lease` (reservation lifetime without renewal) | Consumer `AckWait` | 60 s, equal by design. The driver checks at startup that each consumer's `AckWait` equals `queue.Lease` and refuses to start otherwise. |
| `queue.Heartbeat` (renewal interval) | `msg.InProgress()` | Every 15 s, from the framework |
| Crash recovery ("another worker reclaims its in-flight jobs roughly a minute later", `queues.md#running-workers-in-production`) | Redelivery after `AckWait` | ~60 s, as documented |
| Job `Timeout` (default 60 s, ADR-0009 caps it per tenant) | Not seen by NATS | The worker keeps renewing while the job runs, so a 15-minute job holds its message the whole time. |

If the framework ever changes `Lease` or `Heartbeat`, the startup check fails loudly instead of silently double-running jobs.

#### 1.6 `MaxDeliver` against `Tries`, `RetryFor` and `MaxErrors`

- `MaxDeliver` = -1 on every consumer. If NATS stopped delivering after N tries, the job would sit unacknowledged and invisible: never recorded in `failed_jobs`, never indexed in `core_failed_jobs`, and never retryable. ADR-0009's releases (slots, rate limits, breakers) would also burn through any finite `MaxDeliver` quickly, because releases count as deliveries.
- No consumer `BackOff` list: backoff is the delay the worker passes to `Release`, from `JobOptions().Backoff` (`queues.md#job-options`).
- Advisory events for "max deliveries reached" therefore never fire. Alerting on stuck work uses `NumAckPending` and redelivery counts in consumer info (§7.3).

#### 1.7 Payload size

- The NATS server's `max_payload` defaults to 1 MB and is configurable (the docs advise keeping it small, a few MB at most). Headers count toward it. B33 confirms the figures for the pinned version.
- Our jobs carry plain IDs (ADR-0008 §4, ADR-0009 §2.4), so payloads are a few KB. Chains carry the encoded rest of the chain, and batches carry member IDs, so they grow, but stay far below 1 MB at realistic sizes.
- **Decision:** no overflow in the first version. `Push` refuses a payload above `max_payload − 8 KB` (headroom for headers) with `natsq.ErrPayloadTooLarge`, naming the job and queue, never the payload. The spike measures the largest real payloads (chains, batches, workflow advances, broadcasts).
- **Extension if needed:** overflow into a JetStream Object Store bucket `queue-overflow` with key `tenants/{id}/<msgid>` (or `platform/<msgid>`), the message carrying only the key, deleted on `Delete`. That mirrors the `sqs` driver's cache overflow (`queues.md#large-payloads`), which custom drivers do not get.

#### 1.8 Deduplication with `Nats-Msg-Id`

- **What it gives:** exactly-once *storage* of one `Push` call even when the client retries the publish after a lost ack or a reconnect. The ID is per `Push` call, generated by the driver, and the stream drops a repeat within its `Duplicates` window (2 minutes).
- **What it does not give:** deduplication of two dispatches of the same logical work. The driver sees opaque payloads (`go doc go.laravel.com/queue Driver`), and `DeduplicationID` is documented for SQS FIFO only ("other drivers ignore `OnGroup` and `DeduplicationID`", `queues.md#fifo-queues`). Logical idempotency stays where ADR-0009 §2.7 and `state-machines.md` §0 put it: compare-and-set transitions, dedupe keys and `IdempotentRetry`. The outbox relay (§8.2) uses its own row ID as the message ID, so a relay crash between publish and delete does not double-publish inside the window.
- `queue.OnGroup` and `queue.DeduplicationID` are banned in application code by the guard: they would suggest guarantees that `natsq` does not give.

### 2. Delayed jobs

Delays are load-bearing: ADR-0009 delays bulk dispatches and workflow starts over a limit ("delayed, never dropped"), fan-out jitter (up to 30 s), debounced jobs (`DebounceFor`), `queue.DelayUntil` timers (`state-machines.md` §0 item 4), and every workflow sleep, wait timeout and step backoff, some of them **days** long (`workflows.md#sleeping`). `queuetest.TestDriver` also requires 2-second delays to arrive within 4 seconds.

Releases are not pushes: `Release(delay)` uses `NakWithDelay` on the existing message (§1.3), so only `Push` with a delay needs a mechanism.

#### 2.1 Primary: JetStream message scheduling (B23)

Our understanding of the NATS documentation and of the architecture decision on message schedules: from server 2.12, a stream with `AllowMsgSchedules` accepts a message with the header `Nats-Schedule: @at <RFC 3339 time>` and `Nats-Schedule-Target: <subject>`. The server holds it and, at the due time, publishes its data to the target subject in the same stream, then removes the schedule message. One schedule is kept per subject.

Driver use:
- `Push(ctx, "commerce.t42", payload, d)` publishes to `s.commerce.t42.<msgid>` with `@at now + d` and target `q.commerce.t42`, with `Nats-Msg-Id = <msgid>`. One subject per scheduled message, because a subject holds one schedule.
- The schedule subjects are outside every consumer filter (`s.` vs `q.`), so WorkQueue's non-overlap rule holds and no worker sees a job before it is due.
- `Sizes.Delayed` counts the messages on `s.<base>.>` (B27). `Clear` purges `s.<base>.>` too.
- Time is the **server's** clock at the due time. `queue.DelayUntil` computes the delay on the application clock (`queues.md#connections-queues-and-delays`), so test time travel still works, because tests never use this driver.

B23 checks: that the feature is GA (not preview) in the pinned 2.12.x; that it works on a WorkQueue, R3, file stream; that schedules survive a leader change and a full cluster restart; that precision is about a second; that delays of 30 days work; and what each pending schedule costs in memory.

#### 2.2 Why not other in-NATS tricks

- **Publish now with an "available at" header, and `NakWithDelay` until due.** The parked message holds a slot in `MaxAckPending`, its delivery count grows with every park (breaking §1.4), and a mass of parked messages (a 50,000-job bulk import delayed by ADR-0009 §2.2 step 5) sits in consumer state. Rejected.
- **A separate timer stream with its own mover consumer** that parks with `NakWithDelay` and republishes when due: keeps attempts clean but still parks every delayed job in consumer state for up to days, and adds a mover. Kept only as a second fallback if both §2.1 and §2.3 fail.

#### 2.3 Fallback if B23 fails: a central delay table and an in-worker mover

- Table `queue_delays` on the **central** database (Core migration in `migrations.All`, on the central allow-list with the reason "framework-level infrastructure for the queue driver; payloads are tenant-scoped jobs, the same as `failed_jobs`"): `id` (uuid, used as `Nats-Msg-Id`), `queue`, `payload` (bytea), `available_at` (timestamptz), `created_at`. Index `(available_at)`.
- `Push` with a delay inserts a row. It runs on the default (central) connection through `tenancy.Central`'s handle, never inside the caller's tenant transaction (the framework already pushes after commit, `queues.md#jobs-and-database-transactions`).
- **Mover:** every worker process runs one goroutine that every second claims up to 500 due rows with `select … where available_at <= now() order by available_at for update skip locked limit 500`, publishes each with `Nats-Msg-Id = id`, and deletes the claimed rows in the same transaction after the PubAcks. Row locks make it safe on every worker at once, with no `OnOneRunner` and no scheduler dependency: the scheduler's one-minute tick (`scheduling.md`) is far too coarse for 2-second delays and 30-second jitter. A crash between publish and delete republishes the same IDs, which the 2-minute dedupe window absorbs.
- Cost: one indexed query per worker process per second on central (about 50 to 100 queries per second at ADR-0006's replica counts), plus one insert per delayed dispatch. Acceptable, but it puts timers back on the most shared component, which is why it is the fallback, not the choice.
- `Sizes.Delayed` = `count(*) where queue = ?`.

### 3. Per-tenant fairness

#### 3.1 How the tenant reaches the driver

`Push` receives only `queue`, `payload` and `delay` (`go doc go.laravel.com/queue Driver`), and the payload is opaque. The tenant therefore travels in the **queue name**:
- The Core dispatcher (F-001 D-17, ADR-0009 §2.2) already knows the job's tenant and chooses the queue with `queue.OnQueue(...)` (`queues.md#connections-queues-and-delays`). With COR-29, step 4 picks `<base>` (lane and `-high` / `-low`); this ADR adds: **when the connection is tenant-aware, append `.t<id>`**. Workflow starts do the same through `workflow.OnQueue` on the `PendingStart` (ADR-0009 §2.2), and since the queue chosen at start "applies for the run's whole life" (`workflows.md#starting-runs`), every advance of a tenant's run lands on its tenant subject.
- "Tenant-aware" is a boolean set once in `configure` from `QUEUE_CONNECTION == "nats"` and handed to the `tenancy` package. With the `database` driver (local, CI) no suffix is added, because a worker serving `--queue=commerce` would never see `commerce.t42` rows in the `jobs` table.
- By default "each job in the chain uses its own connection and queue"; `OnQueue` before `Dispatch` sends every job of the chain to one queue (`queues.md#job-chains`), and the same holds for batches (`queues.md#job-batches`). COR-29's tenant-aware chain and batch helpers therefore always set `OnQueue(<base>.t<id>)`; a chain or batch built otherwise would lose the tenant subject for its later jobs (they would land on `q.<base>._`, still correct, just outside per-tenant counts).
- Queued listeners, broadcasts and mail queued outside the dispatcher arrive without a suffix and land on `q.<base>._`. They keep ADR-0009 §2.2's rule: a queued listener does little work, or dispatches through `tenancy.Dispatch`.
- **Module code never sees any of this.** Modules call `tenancy.Dispatch`; the guard keeps them off `queue.OnQueue`.
- At execution, `tenancy.Job` (ADR-0009 §2.4) reads `queue.AttemptOf(ctx).Queue()`: it strips `.t<id>` to find the module and lane, and **fails the job if the suffix's tenant differs from the job's `TenantID`** (a defence in depth that costs one string comparison).

#### 3.2 Options for native fairness

| Option | How | Cost at 200 tenants × ~24 base queues | Verdict |
|---|---|---|---|
| F1: one consumer per base queue, tenant subjects | §1.2. Delivery is in stream order across tenants | ~25 consumers in total, plus lanes | **Chosen.** Fairness comes from ADR-0009's caps. |
| F2: one consumer per tenant and base queue, created lazily, with an inactivity threshold; the driver does deficit round-robin over tenants with pending messages (one stream-info call with subject filter `q.<base>.*` gives the per-tenant counts) | Real fairness at reservation time, no wasted releases | Up to ~4,800 durable consumers (about 1,200 if only 50 tenants are active), each replicated R3 with its own consensus group; consumer churn as tenants go idle; a WorkQueue stream forbids a catch-all consumer next to them, so it is all or nothing per stream; every `Reserve` makes one more API call | **Deferred.** Revisit if ADR-0009 Action item 9 (release churn) fails its load test. B32 measures the consumer cost if it comes to that. |
| F3: `MaxMsgsPerSubject` with "discard new per subject" as a hard per-tenant backlog limit in the server | The stream refuses the tenant's next publish | None | **Rejected** for module queues: a refusal is a drop unless the dispatcher catches it, and ADR-0009 D24 rule 1 says delayed, never dropped. Could be a very high safety ceiling later. |
| F4: consumer priority groups (server 2.11) | Overflow and pinned-client policies between consumers | — | Not a fairness tool. Not used. |

#### 3.3 What changes in ADR-0009

- **Kept, unchanged:** concurrency slots, rate limits, breakers, the critical class and its reserved slots, `-low` spill-over and `worker-<module>-low`, delayed bulk at the hard backlog, the `core` / `core-tenant` split. NATS makes none of them redundant: they act at execution time on shared capacity, which no backend does for us.
- **Improved:** the dispatcher's backlog check (ADR-0009 §2.2 steps 4 and 5) can read an **exact** per-tenant count from the stream (subject filter `q.<base>.*`, one call per base queue, memoised per process for 5 s) instead of the approximate `t:{id}:pending:…` cache counter. It counts messages still stored, including running and released ones, which is the right measure of what a tenant has in front of others. Recommendation for COR-29: use the stream count on `nats` and keep the cache counter only for the `database` driver. COR-29's architecture decides (B27).
- **New tools:** `Clear("commerce.t42")` purges one tenant's backlog of one queue (operator action and tenant purge); per-tenant depth in the console comes from the stream.
- **Name rules:** ADR-0009 §2.1's SQS character rule is replaced by §1.2's rule (§10).

### 4. Failed jobs

- `natsq` does not implement `queue.Failer`, so the worker records permanent failures in `failed_jobs` on `DB_QUEUE_FAILED_CONNECTION`, which is the central database (ADR-0008 B10, `queues.md#the-jobs-table`), and then calls `Delete` (ack) on the message.
- ADR-0009 §2.7's index `core_failed_jobs` keeps working unchanged: the `queue.JobFailed` listener fires on the worker after the job is recorded (`queues.md#events`).
- **Retry** uses `queue.From(ctx).Failed().Find` then `queue.Retry` (`go doc go.laravel.com/queue Retry`). Because `failed_jobs.queue` holds the tenant queue (`commerce.t42`, from `Reserved.Queue()`), the retry lands on the tenant's subject. Forget and flush use `Failed().Forget` and the index, as in ADR-0009.
- **This removes ADR-0009 B13** (failed jobs living in the Laravel Cloud dashboard): per-tenant retry and forget from our console work from day one on `nats`.
- `queue:flush --hours=336` stays scheduled (ADR-0009 §2.7).

### 5. Batches, chains and workflows

- **Batches**: `job_batches` and `job_batch_jobs` stay on the default (central) database "whichever queue driver runs the jobs" (`queues.md#the-batches-tables`). Their jobs run on NATS.
- **Chains**: "each job is dispatched only after the previous job succeeds" (`queues.md#job-chains`), by the worker. Nothing NATS-specific; the queue rule is in §3.1.
- **Debounce, `MaxErrors`, pause, restart**: framework state in the default cache store (`queues.md#debounced-jobs`, `#limiting-errors`, `#pausing-queues`, `#restarting-workers`), unchanged. `queue:pause nats:commerce` pauses a base queue; pausing a tenant queue is not possible (the worker checks the names it serves), which is why ADR-0009's per-tenant pause stays in the breaker.
- **Workflows** run on the connection and queue chosen at start (`workflows.md#starting-runs`), so they run on `nats` in production, and every sleep is a delayed push (`workflows.md#sleeping`): §2 must handle days. The workflow store stays on central (`DB_WORKFLOW_CONNECTION`, ADR-0008 B10). `workflow:recover` stays scheduled (`workflows.md#commands`) as the safety net for a wake-up lost between saving a run and queueing its advance, which matters more now that NATS can be unreachable (§8).
- B31 confirms that the framework treats `nats` as a connection that can delay jobs, as workflows require (`queue.Queue.Delays` reports whether a connection "waits on a backend queue … rather than running immediately on `SyncDriver`").

### 6. Broadcasting and other uses (out of scope)

- Broadcast events are queued jobs (`broadcasting.md`, "Queues and transactions"), so with `QUEUE_CONNECTION=nats` they run through `Q_BROADCASTS`. Nothing else about broadcasting changes; Reverb stays as ADR-0006 §6 says.
- Once a NATS cluster exists, it could later serve: a Pusher-protocol replacement for WebSockets, a key-value store for locks and rate limits instead of Redis, an event bus between modules or for an extracted module (ADR-0005 §9), TMS position ingestion (ADR-0006 §2), or service-to-service requests. **All out of scope.** Each would need its own ADR; this ADR only makes NATS the queue backend.

### 7. Operations

#### 7.1 Self-hosted 3-node cluster or managed (Synadia Cloud)

| | Self-hosted 3-node JetStream cluster (R3) | Managed NATS (Synadia Cloud, or a Synadia-managed dedicated cluster) |
|---|---|---|
| Where | Phase 2: a `StatefulSet` in our Kubernetes cluster (official Helm chart), one node per availability zone, persistent volumes | Vendor-operated; we connect over TLS with JWT credentials |
| Fits Phase 1 (Laravel Cloud)? | No: Cloud runs our binary, not stateful services. A cluster on separate VMs would need a network path from Cloud (B28). | Yes, if Cloud workers can reach it (B28) |
| HA | R3 streams survive the loss of one node; we own placement across zones | Vendor's SLA; we check R3 and the region (B29) |
| Monitoring | Full: `/varz`, `/jsz` monitoring endpoints, Prometheus exporter, NATS Surveyor; KEDA's NATS JetStream scaler reads `/jsz` | Vendor dashboards and system events; the `/jsz` endpoint KEDA needs is probably not exposed (B29), so KEDA uses ADR-0006 D3's metrics-API scaler on `Sizes` |
| Operations burden | Upgrades, disks, certificates, accounts, on-call | Low |
| Cost | Three nodes with SSD volumes, always on, plus our time | Usage- or tier-based; check limits on streams, consumers, storage and payload size (B29) |
| Data residency | Our region, our disks | The vendor's region choice |
| Latency | In-cluster, sub-millisecond network | Cross-provider network from Cloud or our cluster; publish adds a round trip to every dispatch |

**Recommendation:** Phase 1 uses **Synadia Cloud in the same cloud region as the application**, if B28 and B29 pass, because Laravel Cloud cannot host a stateful cluster. Phase 2 (Kubernetes) defaults to the **self-hosted 3-node R3 cluster** in the application's cluster, which gives KEDA's native scaler, private networking and no per-message vendor cost. The move is a configuration change (`NATS_URL`, `NATS_CREDS`) plus a drain of the old cluster (switch dispatch, let workers drain the old streams, then retire them, the same "switch, then drain" as ADR-0009 §2.5).

#### 7.2 Cluster configuration (self-hosted)

- **Version:** pin a 2.12.x server (needed for message scheduling, B23) and a matching `nats.go` release; upgrade on patch releases. Record the pin in the IaC module and in `go.mod`.
- **Storage:** file storage on SSD volumes per node, sized for the sum of stream `MaxBytes` plus headroom; JetStream encryption at rest turned on (payloads contain tenant IDs and record IDs, never personal data by rule, but defence in depth).
- **Security:** TLS on client and route connections. Decentralised auth in operator mode: one account `APP` per environment with JetStream enabled, and users signed with NKeys and JWTs, issued by `nsc`. Least privilege per role: web and API users may publish to `q.>` and `s.>` and use the JetStream API for publishing; worker users may also fetch, ack and read consumer and stream info; an `ops` user manages streams. The `.creds` files live in the secret manager (Phase 1: Cloud environment secret written to a file at boot; Phase 2: External Secrets into a Kubernetes `Secret` mounted read-only), as ADR-0006 §10 does for other secrets. Never in the repository.
- **Monitoring:** the Prometheus NATS exporter (or NATS Surveyor with the system account) for server, stream and consumer metrics; alerts on: a node down or a stream with fewer than 3 current replicas; consumer `NumPending` and oldest-message age per base queue; `NumAckPending` near `MaxAckPending`; redelivery rate; stream bytes above 80 % of `MaxBytes`; publish errors and latency from the driver (logged and traced with `OTEL_*`, ADR-0006 §3); the outbox backlog (§8.2).
- **Backups:** work-queue streams hold in-flight jobs, not records of truth: the truth is in the tenant databases, failed jobs in `failed_jobs`, workflow runs in the workflow store. Durability comes from R3 replication. Stream snapshots (`nats stream backup`) are taken before every server upgrade and kept for a week, for disaster recovery of the backlog only. After a full loss, recovery is: restore a snapshot if fresh, then run the reconciliation sweeps (`domain-model.md` §9), `workflow:recover` and the outbox relay.
- **Upgrades:** rolling, one node at a time, using lame-duck mode so clients move to the other nodes before a node stops; check that every R3 stream has a current quorum before moving to the next node.
- **Streams and consumers as code:** IaC (the NATS Terraform provider, or the NACK controller in Kubernetes, chosen in the spike) declares accounts, streams and consumers per environment and per lane. A lane is created by an IaC change, as ADR-0009 §2.5 requires, now creating a stream and three consumers per module instead of SQS queues.

#### 7.3 Workers and autoscaling

- Worker commands name the connection: `./app queue:work nats --queue=commerce-high,commerce,commerce-low --concurrency=16 --sleep=1` (`queues.md#worker-options`). Roles and queue lists are ADR-0009 §7's.
- **Phase 2, KEDA:** the **NATS JetStream scaler** per worker deployment, pointed at the cluster's monitoring endpoint with the account, stream and consumer (`w-commerce`, and so on), scaling on consumer lag. For a deployment serving several queues, one trigger per consumer. This **resolves ADR-0006 D3** for the self-hosted cluster. With a managed cluster without `/jsz`, the fallback stays D3's metrics-API scaler on an internal endpoint that returns `Sizes` (which `natsq` implements).
- Ack wait (60 s) and graceful stop: ADR-0006's `terminationGracePeriodSeconds` above twice the longest job `Timeout` still applies (`queues.md#running-workers-in-production`); in-flight messages of a killed pod come back after 60 s.

#### 7.4 Local development

- **Default: the `database` driver**, unchanged (`QUEUE_CONNECTION=database`, `npm run dev` runs a worker). Developers need nothing new.
- **Optional:** `nats-server -js` (single node, R1 streams) for work on the driver or to reproduce a production issue; a script `scripts/nats-dev.sh` starts it in Docker and creates the streams and consumers from the same IaC definitions with R1.

#### 7.5 CI

- **Application tests keep using fakes**: `queuetest.New(client)` and the `sync` connection (`queues.md#testing`). No test of application code needs NATS, and `tests/architecture` guards do not change, apart from the new rules in Action item 7.
- **Driver tests run against a real server**: a separate CI job starts `nats:2.12` with `-js` (a `docker run` step, because a service container cannot pass arguments) and runs `go test ./support/natsq/...` with `NATS_TEST_URL` set. It runs `queuetest.TestDriver(t, driver)` (without `Unordered()` if B24 confirms FIFO per queue, with it otherwise) and our own tests: tenant subjects and `Reserved.Queue()`, delayed pushes of days (with the scheduler), `Clear` of one tenant, `Sizes`, `ErrPayloadTooLarge`, dedupe on a retried publish, and startup checks (`AckWait`, missing consumer). The tests skip when `NATS_TEST_URL` is unset, so `scripts/verify.sh` stays runnable without NATS locally.
- A nightly job runs the failover tests against a 3-node cluster in Docker: kill the stream leader during publishes and fetches; no acknowledged publish is lost and no job is lost.

#### 7.6 Laravel Cloud (Phase 1): a flagged risk to ADR-0006

- Cloud's managed queues and their autoscaling are tied to the `cloud` connection (`queues.md#running-workers-on-laravel-cloud`). With `QUEUE_CONNECTION=nats`, Cloud's queue-based autoscaling has nothing to read, and failed jobs no longer go to the Cloud dashboard (an improvement, §4).
- Unknown (B28): whether Cloud applications and workers can open outbound TLS connections to an external NATS endpoint (port 4222, or WebSocket on 443 as a fallback), whether Cloud worker clusters can run `queue:work nats …` with our queue lists, and how they scale without managed-queue metrics (CPU-based, or a fixed size).
- **If B28 fails, the Phase 1 deployment target changes**, and that goes back to the product owner, because it touches ADR-0006 §4. The two ways out: (a) move to Kubernetes (Phase 2) before the first production tenant, or (b) run Phase 1 on `cloud` queues with ADR-0009's B12 and B13 limits and switch to NATS at the move to Kubernetes, which delays the product owner's decision rather than reversing it. This ADR recommends (a) if the spike shows the Kubernetes platform work fits before COR-29 ships, otherwise (b) with an explicit date.

### 8. Failure isolation

NATS is now **one shared component for all tenants' background work**, in the same class as the central database and Redis in ADR-0009 §5.

#### 8.1 High availability

- R3 file streams on three nodes in three zones: a stream keeps accepting publishes and deliveries while two of its three replicas are up. Losing one node is invisible to the application apart from a short leader election (seconds) during which publishes may time out and are retried by the driver with the same `Nats-Msg-Id`.
- Clients connect with every seed URL and reconnect automatically. The driver **disables the client's reconnect buffer** for publishes (B30): a publish during a disconnection fails within `NATS_PUBLISH_TIMEOUT` instead of being buffered and replayed later, outside the caller's knowledge and possibly outside the dedupe window.
- Separate streams per module keep a full or broken stream local to its module; `Q_CORE` is separate so control-plane work never waits on a tenant module's storage.
- Losing two of three nodes, or the whole managed service, stops all background work. Web requests that do not dispatch keep working.

#### 8.2 Dispatch while NATS is unavailable: a transactional outbox for critical jobs

What happens without an outbox:
- a dispatch **outside** a transaction returns the error to the caller; handlers fail the request, jobs retry;
- a dispatch **inside** a transaction is pushed after the commit; if the push fails, "your data stays committed, and `db.Transaction` reports the error rather than returning it" (`queues.md#jobs-and-database-transactions`). The order is paid, but the fulfilment job is gone. Today only the reconciliation sweeps (`domain-model.md` §9) and timer safety nets (`state-machines.md` §0) catch that.

**Recommendation:** a transactional outbox **for the critical class** (ADR-0009 §2.4: payment results, fulfilment after payment, refunds in progress, stock and attempt timers, the paid-order receipt, password reset and verification mail).

- Table `core_job_outbox` in **each tenant database** (Core tenant migration, so the row commits atomically with the state change it belongs to): `id` (uuid, used as `Nats-Msg-Id`), `job` (registered job name), `data` (jsonb, the job's fields, plain IDs only), `queue`, `delay_until` (nullable), `created_at`, `attempts`, `last_error_code`. Index `(created_at)`.
- `tenancy.Dispatch` of a critical-class job, when `ctx` is inside a transaction, also inserts an outbox row with the same transaction, then dispatches as usual. The framework pushes after commit; the row is deleted after a successful push through `db.AfterCommit` (`database.md#after-commit-work`) in the same tenant scope.
- **Relay:** a scheduled control-plane job every minute (`OnOneRunner`, `WithoutOverlapping`, `scheduling.md`) fans out one job per active tenant on `core` (ADR-0009 §2.8 pattern). Each job, inside `tenancy.Run`, re-dispatches rows older than 2 minutes with the row ID as `Nats-Msg-Id` and deletes them after the PubAck. A tenant's relay failing never blocks another's.
- Duplicates are possible (the original push succeeded but the delete was lost). Critical jobs are already required to declare `IdempotentRetry` (ADR-0009 §2.7), so a duplicate is safe by rule.
- **Not for every job:** writing an outbox row for every dispatch doubles writes on the tenant databases and the relay's work for jobs whose loss is tolerable (search re-indexing, analytics, notifications that a sweep re-sends). Non-critical dispatch failures stay reported errors, as today.
- Scope: COR-29 already introduces the critical class; the outbox belongs to the driver's catalogue item (§11) or to COR-29, decided by the product manager. It is backend-neutral and would have been worth having on SQS too.

#### 8.3 Other failure modes

| Failure | Blast radius | Mitigation |
|---|---|---|
| One NATS node down | None visible; a few seconds of publish retries | R3, driver retry with the same message ID, alert |
| Quorum lost on one module's stream | That module's dispatch and processing | Other modules' streams have their own leaders; alert; outbox holds critical jobs; sweeps and `workflow:recover` catch the rest after recovery |
| Whole cluster or managed service down | All background work, and every request that dispatches outside a transaction | Outbox for critical jobs; handlers that dispatch fail with a retryable error; sweeps; runbook |
| A stream at `MaxBytes` (a module flood) | That module's new dispatches fail (discard new) | ADR-0009's spill-over and hard backlog keep a tenant from reaching it; alert at 80 %; raise the limit through IaC |
| `NumAckPending` at `MaxAckPending` | That base queue stops delivering new messages | Sized above concurrency plus the released backlog (B26); alert at 80 % |
| Worker partitioned from NATS while running a job | The job's lease expires, another worker runs it | Idempotent jobs (ADR-0009 §2.7); B25 decides whether the old worker can tell |
| A clock skew between app and NATS | Scheduled delays fire a little early or late | NTP on every node; delays are "not before", never correctness rules (`state-machines.md` §0) |

ADR-0009 §5 row 9 ("shared queue backend down") is restated by this section.

### 9. Phasing and ownership

1. **Spike** (Action item 2): B23 to B33 against a 3-node 2.12.x cluster, `queuetest.TestDriver`, failover, scheduling, payload sizes, Laravel Cloud reachability.
2. **Driver item** (new catalogue item, before COR-29, §11): `support/natsq`, registration, IaC for streams, consumers and accounts, CI job, monitoring, runbooks, the outbox for critical jobs.
3. **COR-29** then builds the per-tenant limits on top, using the tenant suffix and the exact counts.

## Options considered

The backend itself was chosen by the product owner. This comparison records the trade-offs that the design must live with.

### Option A: Amazon SQS standard queues (ADR-0009's previous recommendation)
| Dimension | Assessment |
|---|---|
| Complexity | Low: built-in `sqs` driver, delays up to 15 minutes held longer by Laravel, payload overflow |
| Cost | Per request; negligible when idle |
| Scalability | Effectively unlimited, multi-AZ |
| Fit | Failed jobs in `failed_jobs`; KEDA SQS scaler; queues must be created by IaC; no per-tenant subjects, no exact per-tenant counts, no purge by tenant; ties the platform to AWS |

### Option B: Laravel Cloud managed queues (`cloud`)
Zero operations in Phase 1 and autoscaling on depth. But failed jobs live in the Cloud dashboard (ADR-0009 B13), per-queue worker pools are unverified (B12), and it ends at the move to Kubernetes.

### Option C: Redis (`redis`)
Built in and already deployed for the cache. But a failover can lose acknowledged jobs, the backlog lives in memory (a flooding tenant becomes a memory problem for everyone), and the key layout is undocumented (ADR-0006 D3, ADR-0009 §7).

### Option D: The `database` driver
Built in and transactional with central data. But every dispatch and reservation lands on the central database, the most shared component. **Kept for local development and CI.**

### Option E: NATS JetStream with a custom driver (chosen by the product owner)
| Dimension | Assessment |
|---|---|
| Complexity | Medium to high: a driver we own on a beta framework, a stateful cluster or a vendor, accounts and IaC |
| Cost | Three nodes or a managed tier; no per-request cost when self-hosted |
| Scalability | High throughput per stream; streams spread over nodes; lanes as separate streams |
| Team familiarity | New to the team; offset by a small, well-defined driver contract and `queuetest.TestDriver` |
| Gains | Cloud-neutral (same backend on Cloud, Kubernetes, any provider); tenant-level subjects (exact per-tenant counts, purge by tenant, a path to native fairness); failed jobs in our database; native KEDA scaler; durable R3 storage with publish acknowledgements; a cluster that could later serve other needs (§6) |

### Option F: RabbitMQ or Kafka (briefly)
- **RabbitMQ** (quorum queues): mature, delayed delivery needs a plugin, no built-in driver either, and per-tenant queues are as costly as F2. No advantage over NATS for our needs.
- **Kafka**: a log, not a work queue: no per-message ack, release or delay, so `Release(delay)` and leases would have to be rebuilt on top. Rejected.

## Trade-off analysis

- **Ownership vs neutrality.** We trade a built-in driver (SQS) for a driver we must write, test and re-verify on every framework upgrade. In return the backend is the same on every host and the tenant is visible to the backend.
- **Exactness vs simplicity in fairness.** Tenant subjects give exact counts and purge by tenant for almost no cost; per-tenant consumers would give real fairness but at thousands of replicated consumers. We take the cheap half now and keep the expensive half behind a load-test trigger.
- **Native scheduling vs a table.** Native scheduling keeps delays off the central database but depends on a recent server feature (B23); the table is certain but loads central.
- **Outbox for critical jobs only.** A full outbox would make every dispatch survive a NATS outage, at the price of doubled tenant writes and a relay for everything. Limiting it to the critical class covers money and access, where a lost job is a business incident.
- **Phase 1 hosting.** NATS makes Laravel Cloud's queue features unusable and may not even be reachable from Cloud (B28). This ADR flags that the product owner's choice may pull the Kubernetes move earlier.

## Consequences

- Positive:
  - One queue backend on every host; failed jobs in our `failed_jobs` table, so per-tenant retry works from day one (ADR-0009 B13 is gone).
  - The tenant is visible in subjects: exact per-tenant backlog, per-tenant purge, per-tenant depth in the console.
  - Native KEDA scaler for self-hosted clusters (ADR-0006 D3 resolved there).
  - Critical jobs survive a backend outage through the outbox.
- Negative / technical debt:
  - A custom driver on a beta framework: owned code, contract tests, re-verification on every upgrade of `go.laravel.com` and of NATS.
  - A stateful cluster to run (or a vendor to depend on) and a new technology for the team; runbooks and on-call.
  - Delays depend on a recent server feature (B23) or a central table.
  - Laravel Cloud's managed queue features are given up, and Phase 1 hosting may have to change (B28).
  - `OnGroup` / `DeduplicationID` and SQS FIFO features are unavailable (banned by the guard).
- To revisit:
  - Per-tenant consumers (F2) if release churn shows in ADR-0009's load test.
  - Payload overflow to Object Store if a real payload approaches the limit.
  - Self-hosted vs managed at the Phase 2 move.
  - Other NATS uses (§6), each with its own ADR.

## Risks

| Risk | Likelihood / impact | Mitigation |
|---|---|---|
| Message scheduling is missing, preview-only or behaves differently on our stream layout | Medium / high (delays are load-bearing) | B23 first in the spike; the delay-table fallback (§2.3) is fully designed |
| Driver bug loses or double-runs jobs | Medium / high | `queuetest.TestDriver`, failover tests in CI, idempotent jobs, failed jobs in our database, outbox for critical jobs |
| Stale ownership not detectable: two workers run the same job after a long pause | Low / medium | B25; idempotent jobs; heartbeats every 15 s against a 60 s lease |
| NATS outage stops all background work | Low / high | R3 across zones, outbox, sweeps, `workflow:recover`, alerts, runbook |
| Laravel Cloud cannot reach NATS or cannot scale workers without managed queues | Medium / high | B28 in the spike; escalate to the product owner with options (a) and (b) of §7.6 |
| `MaxAckPending` reached by many released-with-delay jobs | Medium / medium | B26 sizing; alert at 80 %; ADR-0009's soft backlog bounds releases |
| Consumer recreated by IaC resets attempt counts | Low / low | `RetryFor` and `MaxErrors` bound tenant jobs; runbook forbids it with a backlog |
| A stream fills (`MaxBytes`) | Low / medium | Discard new (errors, not silent loss), per-module streams, ADR-0009 caps, alert at 80 % |
| Team unfamiliar with NATS operations | Medium / medium | Managed service in Phase 1; runbooks; upgrade rehearsal in staging |
| A framework upgrade changes `Lease`, `Heartbeat` or the driver contract | Low / high | Startup check on `AckWait` vs `Lease`; `queuetest.TestDriver` in CI on every upgrade |

## Verification items

Numbering continues F-001's B22. None of these blocks F-001a.

| # | Item (page to check) | Proposed fallback |
|---|---|---|
| B23 | JetStream message scheduling: `Nats-Schedule: @at …` with `Nats-Schedule-Target`, stream flag `AllowMsgSchedules`, GA in the pinned 2.12.x; works on a WorkQueue R3 file stream with the target in the same stream; survives leader change and full restart; ~1 s precision; delays of 30 days; memory per pending schedule (docs.nats.io, JetStream streams and headers pages; the NATS architecture decision on message schedules in `nats-io/nats-architecture-and-design`) | Central `queue_delays` table and in-worker mover (§2.3); second fallback a timer stream (§2.2) |
| B24 | `NumDelivered` increments on redelivery after `Nak`, `NakWithDelay` and `AckWait` expiry, and not on `InProgress`; per-queue FIFO for fresh messages; `queuetest.TestDriver` passes (docs.nats.io, JetStream consumers: acknowledgement models and message metadata) | Attempt count in a header, `Release` as a delayed republish plus ack (§1.4); run `TestDriver` with `Unordered()` if only ordering differs |
| B25 | Ownership after a lapsed lease: does the server reject or signal an `Ack` / `Nak` / `InProgress` sent for an older delivery after the message was redelivered, so `Delete` and `Release` can return `false` (`DoubleAck` error)? `TestDriver`'s "stale reservations" case (docs.nats.io consumers; nats.go `jetstream` docs) | `Renew` returns true; `Delete` relies on `DoubleAck`; accept rare duplicate runs covered by idempotent jobs; last resort, lease fencing in a JetStream key-value bucket |
| B26 | `NakWithDelay` with delays up to 1 hour persists across leader changes and restarts; how released-with-delay messages count against `MaxAckPending`; memory per pending redelivery (docs.nats.io consumers) | Releases above a threshold become a delayed republish plus ack (depends on §2); raise `MaxAckPending` |
| B27 | Stream info with a subject filter returns per-subject counts for ~200 subjects per base queue cheaply; stream purge with a subject filter on a WorkQueue stream with an attached consumer returns the purged count; counting schedule subjects for `Sizes.Delayed` (docs.nats.io stream info and purge API) | ADR-0009's cache counter for backlogs; `Sizes.Delayed` = 0 with a separate metric from the driver; `Clear` returns 0 with a documented note |
| B28 | Laravel Cloud: outbound TLS to an external NATS (4222 or WebSocket 443), secrets as a creds file, worker clusters running `queue:work nats --queue=…` and how they scale without managed queues (extends ADR-0006 D2, replaces ADR-0009 B12) | Escalate to the product owner: Kubernetes before the first production tenant, or `cloud` queues until the move (§7.6) |
| B29 | Synadia Cloud: R3 availability, region, limits on streams, consumers, storage and `max_payload`, message scheduling support, and access to `/jsz` for KEDA (docs.synadia.com) | Self-hosted cluster; KEDA metrics-API scaler on `Sizes` (ADR-0006 D3) |
| B30 | nats.go: with the reconnect buffer disabled, a JetStream publish during a disconnection fails within the timeout and is not replayed later; behaviour of the PubAck wait during a leader election (nats.go docs) | Shorter publish timeout plus our own retry with the same `Nats-Msg-Id`; outbox covers critical jobs |
| B31 | Framework: queue names containing `.` work in `OnQueue`, `workflow.OnQueue`, `failed_jobs.queue`, `queue:retry`, `queue:clear nats --queue=commerce.t42` and `queue:pause` parsing; a `Reserved.Queue()` that differs from the served base name breaks nothing (pause checks, events, `AttemptOf(ctx).Queue()`); `Queue.Delays("nats")` is true so workflows accept the connection (`go doc go.laravel.com/queue Queue.Delays`) | A different separator that is legal in subject tokens (for example `commerce~t42`), mapped by the driver |
| B32 | Cost of ~1,200 to 4,800 durable R3 consumers (CPU, memory, Raft traffic, creation and deletion churn) if F2 is ever needed (docs.nats.io, JetStream clustering and consumer guidance) | Stay on F1 with ADR-0009 caps; per-tenant consumers only on dedicated lanes |
| B33 | Pins and limits: the 2.12.x server and `nats.go` versions; `max_payload` default 1 MB and recommended maximum; `Duplicates` window default 2 minutes; encryption at rest; publish p99 and throughput for an R3 file stream at our target load (2,000 messages per second per module stream) (docs.nats.io server configuration and JetStream pages) | Tune the cluster; split a hot module's stream by queue; payload overflow (§1.7) |

## SQS-specific constraints elsewhere, restated for JetStream

These statements in other documents were written for SQS or Laravel Cloud. They stay in those files with "superseded by ADR-0010" notes; this table is the authoritative JetStream reading.

| Where | Original constraint | JetStream equivalent |
|---|---|---|
| ADR-0009 §2.1 | Queue names use only letters, digits and hyphens because of SQS naming; rules out `commerce.t42` | Base queue names use `[a-z0-9-]`; `.` is reserved as the tenant separator added by the dispatcher (`commerce.t42` → subject `q.commerce.t42`); `*`, `>` and whitespace are illegal in subject tokens (§1.2). A guard checks job and workflow default queues. |
| ADR-0009 §2.5 ("infrastructure-as-code creates the SQS queues `<module>[-high\|-low]-<L>`") and §7 ("three SQS queues per module", "KEDA's SQS scaler") | A lane means new SQS queues and an SQS scaler | A lane means a stream `Q_LANE_<L>` (or subjects on an existing stream) plus one durable consumer per lane queue (three per module), created by IaC, and KEDA NATS JetStream triggers per consumer (§1.2, §7.3). Cost is server resources per stream and consumer, not per request. Lane retirement checks `Sizes` (implemented by `natsq`) instead of CloudWatch. |
| ADR-0009 §2.3 and Option Q3 | SQS FIFO with a message group per tenant gives per-tenant order but cannot delay jobs | No FIFO-group equivalent is used. Ordering is never relied upon (`state-machines.md` §0). Delays use message scheduling (§2). Per-tenant serial delivery could be built with per-tenant consumers and `MaxAckPending = 1`, which is F2 and deferred (§3.2). `OnGroup` and `DeduplicationID` are ignored by `natsq` and banned by the guard. |
| ADR-0009 B12 | Laravel Cloud runs separate worker clusters per queue list and can use our SQS queues | Replaced by B28 (Cloud reaching NATS and scaling `queue:work nats`). In Phase 2, worker deployments per lane scale with KEDA's NATS scaler. |
| ADR-0009 B13 | Failed jobs on `cloud` live in the Cloud dashboard | Removed: `natsq` does not implement `Failer`, so failures land in `failed_jobs` on central (§4). |
| ADR-0009 B14 | Do `sqs` and `cloud` implement `Sizer`? Otherwise CloudWatch | `natsq` implements `Sizer` from consumer and stream info (§1.3); B27 checks the per-tenant and delayed counts. |
| ADR-0009 §5 row 9 | "SQS is a multi-AZ regional service"; outbox as "the next step" | R3 cluster across zones (§8.1) and the outbox for critical jobs, now recommended (§8.2). |
| ADR-0009 §2.7 last bullet | Failed jobs on `cloud` need the Cloud dashboard | Does not apply on `nats`. |
| `state-machines.md` §0 item 4 | "Delays longer than SQS's 15-minute limit are held by Laravel"; "Module queues must not be FIFO queues, because FIFO queues cannot delay jobs" | JetStream has no 15-minute cap: a delayed push of any length is one schedule message (§2.1), or a row in the delay table (§2.3). Module queues are plain WorkQueue subjects that always support delays; there is no FIFO mode to avoid. The safety-net sweep for every timer stays, and `workflow:recover` stays scheduled. |
| ADR-0006 §3 "Queues", §4 ("the `cloud` queue connection becomes `redis` with an env change"), §9 Redis row ("Queues on Cloud are SQS-backed") | Cloud managed queues, then Redis or SQS | `QUEUE_CONNECTION=nats` with `NATS_URL` and `NATS_CREDS` on every host; durability from R3 file storage; `database` locally. |
| ADR-0006 D3 | KEDA cannot read the Redis queue layout | KEDA NATS JetStream scaler on a self-hosted cluster; metrics-API fallback on a managed one (§7.3). |

## Action items

1. [ ] **Tech lead:** confirm or change the design (§1 to §9) and the verification items; until then they are proposed.
2. [ ] **Spike** (before the driver's architecture, about 3 to 5 days): a 3-node 2.12.x cluster in Docker; B23 to B27 and B30 to B33; a prototype `natsq` passing `queuetest.TestDriver`; leader-kill tests; measured payload sizes of chains, batches, workflow advances and broadcasts; B28 and B29 with a trial Synadia Cloud account and a Laravel Cloud preview environment. Output: a spike note under the driver item's feature folder and updates to this ADR's verification table.
3. [ ] **Product manager:** add a catalogue item for the driver and cluster, placed **before COR-29** (proposed ID COR-36, MVP, M1): "NATS JetStream queue driver, cluster and critical-job outbox": `support/natsq`, IaC for accounts, streams and consumers, monitoring and alerts, runbooks, CI job, the critical-job outbox (§8.2), and the dispatcher's tenant suffix. Note that COR-29 depends on it (exact counts, tenant subjects), that COR-31's B13 dependency is removed, and that COR-32 reads depth from `natsq`'s `Sizes`. Record the product owner's decision (backend = NATS) in the decision log. Raise B28's possible change to Phase 1 hosting as an open question for the product owner.
4. [ ] **Driver feature (COR-36):** requirements and architecture through the normal workflow; resolve B23 to B31 there.
5. [ ] **COR-29 architecture:** append the tenant suffix in `tenancy.Dispatch` and `StartWorkflow` when the connection is tenant-aware; strip and check it in `tenancy.Job`; read exact backlogs from the stream on `nats` (B27); use the outbox for critical jobs if the product manager places it there.
6. [ ] **Scripts and CI:** add `NATS_URL`, `NATS_CREDS`, `NATS_TLS_CA`, `NATS_PUBLISH_TIMEOUT`, `NATS_QUEUE_BLOCK_FOR`, `NATS_STREAM_PREFIX` to `.env.example` (commented, with `QUEUE_CONNECTION=database` unchanged); `scripts/nats-dev.sh` for an optional local server with the streams; a `natsq` job in `.github/workflows/ci.yml` that runs `nats:2.12 -js` and `go test ./support/natsq/...` with `NATS_TEST_URL`; a nightly failover job; `scripts/verify.sh` unchanged (the driver tests skip without `NATS_TEST_URL`).
7. [ ] **Guards in `tests/architecture`:** `support/natsq` is imported only by `bootstrap`; no `queue.OnGroup` or `queue.DeduplicationID` in application code; every `JobOptions().Queue` and `WorkflowOptions().Queue` matches `[a-z0-9-]+`.
8. [ ] **Infrastructure-as-code:** accounts and users per role, streams and consumers per environment and per lane, KEDA `ScaledObject`s with NATS JetStream triggers, monitoring and alert rules.
9. [ ] **Runbooks:** node loss, quorum loss, stream full, `MaxAckPending` reached, outbox backlog, rolling upgrade with lame-duck mode, moving from managed to self-hosted, never recreating a consumer with a backlog.
10. [ ] **ADR-0006 follow-up:** if B28 fails, the product owner chooses between options (a) and (b) of §7.6, recorded as an amendment to ADR-0006 §4.

## Impact on F-001a

**None blocking.** F-001a continues as designed:
- Application tests use `queuetest` fakes and the `sync` connection (`queues.md#testing`); local development and CI use the `database` driver. Nothing in F-001a needs NATS.
- The Core dispatcher of D-17 is unchanged in F-001a: it dispatches on the job's default queue with no suffix. The tenant suffix arrives with the driver item or COR-29, inside the same functions, so module call sites do not change (the reason D-17 exists).
- D-10 and B22 (the `tenancy.ID.MarshalJSON` backstop) act at encoding time, before any driver, so they hold on `nats` unchanged.
- `tenancy.Job(None)` failing a job (AC-6.3) and the job-registry guard are backend-neutral.
- One small forward-compatibility note for F-001a's guard (`tests/architecture/dispatch_test.go`): nothing to add now; Action item 7's queue-name rule can join it later.
