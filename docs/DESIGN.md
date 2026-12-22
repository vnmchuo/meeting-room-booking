# Design notes

## Components

The modular monolith has one binary and one PostgreSQL database. `cmd/api` wires configuration, pool, migrations, seed, HTTP server and worker. `internal/httpapi` handles Chi routes, authentication, role checks, JSON and error mapping. `internal/app` coordinates login, booking transitions and worker scheduling. Pure validation, recurrence expansion and lifecycle rules live in `internal/domain`. `internal/postgres` owns queries, transaction boundaries and embedded migrations. Straightforward reads and room commands use the concrete store directly. This keeps wiring small but ties the application to pgx and makes real-database tests important.

The only public operation is login. Bcrypt verifies passwords. HS256 tokens include issuer, subject, role and expiry. The server derives ownership from the signed identity. Users can access their own bookings and inbox. Admins can view all bookings and change any owner's reservation, subject to the same lifecycle checks. Admins create bookings under their own identity. Notifications always go to the owner. Role changes take effect at token expiry, within an hour.

## Data and concurrency

Users and rooms have unique email and name respectively. Retiring a room preserves its ID for history and reserves its name. Capacity is a search filter. There is no attendee roster. Bookings reference one room and user. Each occurrence is a row and members of a series share a UUID. History is ordered by start time and ID descending. It retains status and final details of individual reservations, without a full edit audit trail. The inbox is ordered by descending notification ID.

Availability is advisory. Two callers can both see a free room. The [migration](../internal/postgres/migrations/001_schema.sql) makes PostgreSQL arbitrate writes with a partial GiST exclusion constraint on equal room IDs and overlapping timestamp ranges. btree_gist supplies equality for bigint. Half-open ranges [start, end) let one meeting start exactly when another ends. Only confirmed and checked-in rows participate. Cancellation or release frees the slot on commit. SQLSTATE 23P01 maps to HTTP 409, as do uniqueness violations and deadlock victims. A failed transaction is rolled back. A client can refresh availability and retry.

Creation takes a shared lock on the active room. Retirement holds an exclusive row lock and then checks outstanding reservations in a fresh READ COMMITTED snapshot. Either the reservation commits first and retirement fails, or retirement wins and creation sees no active room. Editing locks the booking before testing ownership and status, then locks the destination room. Concurrent valid edits serialize and the last one wins. Each mutation increments the revision. The server writes its notification in the same transaction.

The API gives each request 12 seconds within the 20-second HTTP write timeout. PostgreSQL limits lock waits to 4 seconds and each statement to 8 seconds. Each worker pass also has a 12-second context. A timeout aborts pending work. PostgreSQL rolls back the transaction on failure or connection closure. If the commit has already reached PostgreSQL, losing its acknowledgment or the HTTP response can leave the caller unsure of the outcome. Check history before retrying. Idempotency keys would make retries safer.

Booking validation uses the live application clock. After the booking and its events are written, the transaction checks the earliest series start or replays the transition on the original locked row before commit. This covers waits on room locks, exclusion checks and event writes. The check cannot guarantee the time of commit acknowledgment.

## Time and lifecycle

- Clients specify instants with RFC 3339 offsets and should use at most microsecond precision. PostgreSQL stores timestamptz. New and replacement bookings must start in the future and last at most 24 hours. Search can inspect past windows. The same user can book different rooms simultaneously.
- A daily or weekly series contains 2–52 occurrences including the first. The service advances by fixed 24-hour or 168-hour intervals. Local clock time may shift across daylight saving changes. It inserts the whole series and events in one transaction. A single conflict aborts all occurrences. Changes and cancellations affect one occurrence.
- Confirmed bookings may be changed or cancelled strictly before the start. Check-in is allowed from the start inclusive until the earlier of the grace deadline and end exclusive. Checked-in bookings remain reserved to the scheduled end. A past checked-in row means attended. There is no separate completion transition.
- A worker runs at startup and on each tick. It releases unclaimed confirmed rows at or after the deadline, including short meetings that already ended. A room can stay blocked until the next successful tick. The worker also creates reminders for future starts within the lead time. Downtime past a start skips its reminder. Overdue releases catch up on restart.
- Each job locks eligible bookings with `FOR UPDATE SKIP LOCKED`. If a check-in wins the lock, release skips it and rechecks eligibility next tick. If release wins, check-in sees the terminal state. A common table expression writes releases and notifications atomically. A unique key on booking, revision and event suppresses duplicate reminders across retries and workers. Notifications are persisted for polling. They contain event type, booking ID, scheduled start, revision and creation time.

## Operating assumptions and next steps

Compose is for local development with loopback ports and one API instance performing migrations. The API and database clocks should be synchronized. Use HTTPS, a least-privilege application role, separate migration credentials, external secret management and login throttling before public exposure. For larger datasets, batch worker queries and replace offset pagination with cursors. Next product improvements would be time-zone-aware recurrence, series-wide editing with explicit conflict handling and token revocation. Add metrics for booking conflicts and worker lag before scaling the service.
