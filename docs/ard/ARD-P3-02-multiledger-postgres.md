# ARD P3-02 — Multi-Ledger storage implementation and evidence

- **Decision:** implement multiple independent ledgers per company in Memory and PostgreSQL while preserving the existing primary-ledger default.
- **Authorization:** user approved Multi-Ledger scope and the required PostgreSQL schema migration on 2026-11-29/30, conditioned on isolation, ledger-aware idempotency, auditability, atomicity, migration safety, parity tests, acceptance evidence, and scope control.
- **Status:** implementation and repository verification pass on a disposable PostgreSQL 16.15 cluster. Latest full-suite and race evidence is tied to base HEAD `728d43b59eb7a4968005da999a89aad67490619e` plus `docs/evidence/2026-12-01-capability/source_checksums_current.txt` (SHA-256 `18bf2c241f9824bcac835a36335e7cfedeba1fbc27b07fa7f248e9a5d18e2ab7`). Not a production migration or release approval.

## Design

Every ledger-scoped operation obtains the ledger ID from its unit-of-work configuration. PostgreSQL installs it as transaction-local context and the application also uses explicit ledger predicates. Composite keys/foreign keys and RLS provide database enforcement. Posting, reversal, balances, journal sequences, idempotency, audit/checkpoints, year-end closing, public event ingestion, and the already ledger-keyed event mappings include the ledger dimension. Event `LedgerID` is bound to the transaction context; mismatch is rejected. Memory mirrors the isolation and conflict behavior.

The first write to a secondary ledger creates its registry row and `ledger.created` audit record inside the same transaction as the operation. Saving a ledger-scoped public event mapping also appends `event.mapping_saved` to that ledger's audit chain in the same transaction; a fault-injection test proves both mapping and audit roll back together. The implicit historical `primary` ledger is backfilled for existing companies. The implementation intentionally adds no per-ledger currency/policy CRUD API.

## Verification and acceptance evidence

- `TestMultiLedgerPostgresIsolation`: same company, two ledgers, identical idempotency key, posting, reversal, balances and reports, audit, atomic failure, and non-owner RLS behavior.
- `TestMultiLedgerMigrationRollbackSafety`: up/down/up data counts preserved; down migration refuses to remove non-primary ledger data.
- Memory `TestMultiLedgerIsolation`: equivalent posting, reversal, balance, audit and isolation contract.
- `go test -p 1 ./... -count=1 -skip='^TestPostingLatencySLO$'`: Pass on PostgreSQL 16.15; see `docs/evidence/2026-12-01-capability/full_repo_after_current_changes.log`.
- `go test -race -p 1 ./storage/memory ./storage/postgres ./test/concurrency -count=1`: Pass; see `docs/evidence/2026-12-01-capability/race_current.log`.
- `go vet`, architecture, source integrity, API compatibility, and PostgreSQL external-consumer checks: Pass; logs are under `docs/evidence/2026-12-01-capability/`.

## Migration and release limits

No production database was changed. Before applying the migration to a real database, take and verify a restorable backup, capture pre/post row counts and accounting balance totals, inspect constraints/grants, and rehearse lock duration on representative data. The migration adds and validates keys/indexes in a transaction; with unknown production data size, lock and disk impact cannot yet be bounded. Production application-role grants also remain unverified. Rollback refuses when secondary-ledger data exists; recover by forward-fix or restoring a backup rather than discarding those rows.

SLO target remains 1000 TPS, P50 <=15ms, P95 <=50ms. The latest uninstrumented local run after PostgreSQL context batching and SQL lock labels measured 90.538 TPS, P50 171.748ms, P95 201.358ms and P99 296.208ms, so performance acceptance fails and P2 remains open. Results varied across local runs; production workload/environment are unset. Reviewer identity and product-owner release authority are unset. Independent IFRS/IAS review and explicit product-owner GO/NO-GO remain required; implementation cannot grant them.
