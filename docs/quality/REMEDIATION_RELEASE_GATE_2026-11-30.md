# Remediation release gate design — 2026-11-30 (updated 2026-12-01)

This gate describes the checks required for a release candidate. Passing repository automation is necessary but does not grant product GO/NO-GO. The currently recorded run is **NO-GO** because SLO fails and several operational/accounting approvals are unset.

## Checks and evidence

| Gate | Command | Current evidence/status |
| --- | --- | --- |
| Go package and integration suites | `POSTGRES_URL=<isolated PG16> go test -p 1 ./... -count=1 -skip='^TestPostingLatencySLO$'` | Pass; `docs/evidence/2026-12-01-capability/full_repo_after_lock_labeling.log` |
| SLO | `POSTGRES_URL=<isolated PG16> POSTING_SLO_WORKERS=16 POSTING_SLO_OPS=1000 go test -v ./test/benchmark -run '^TestPostingLatencySLO$' -count=1` | **Fail**; latest 90.538 TPS, P50 171.748ms, P95 201.358ms, P99 296.208ms; `slo_after_lock_labeling_2026-12-01.log` |
| Race | `POSTGRES_URL=<isolated PG16> go test -race -p 1 ./storage/memory ./storage/postgres ./test/concurrency -count=1` | Pass; `docs/evidence/2026-12-01-capability/race_after_lock_labeling.log` |
| External consumer | `cd test/external_consumer && go test -v ./... -count=1` | Pass for public API and PostgreSQL host journey; `docs/evidence/2026-12-01-capability/external_consumer_after_lock_labeling.log` |
| API/architecture/static/integrity | `./scripts/check_api_compat.sh`; `./scripts/verify_architecture.sh`; `go vet ./...`; `./scripts/verify_integrity.sh` | Pass; logs under `docs/evidence/2026-12-01-capability/` |
| Migration and ledger proof | PostgreSQL up/down, counts, RLS, idempotency, reports, posting/reversal, failure, Memory parity tests | Pass on disposable PG16.15; no production migration |
| Accounting review | Qualified independent IFRS/IAS review | Not Run: reviewer not appointed |
| Production operations | Target OS/Go/PostgreSQL/resources/workload, role grants, backup restore and target RPO/RTO | Not Set / Not Verified |
| Final release authority | Explicitly appointed project/product owner | Not Set; implementation agent has no GO/NO-GO authority |
| GitHub Actions hosted verification | Repository and manual performance workflows | Not Run; workflow files were syntax-parsed locally only |

GitHub Actions workflows were added: [`accounting-engine-ci.yml`](../../.github/workflows/accounting-engine-ci.yml) runs the repository, PostgreSQL, race, external consumer, API, architecture and integrity checks; [`accounting-engine-release-performance.yml`](../../.github/workflows/accounting-engine-release-performance.yml) is a manual workflow that enforces the approved SLO. Neither hosted workflow has run yet. Current local evidence is in `docs/evidence/2026-12-01-capability/` and `docs/evidence/2026-12-01-p2/`; local passing checks do not replace a hosted run.

## Run order

1. Run static/API checks and the external-consumer module.
2. Run PostgreSQL-backed package and parity suites serially by package (`-p 1`) to avoid concurrent extension DDL and schema cleanup races in the shared test database.
3. Run race tests and migration upgrade/downgrade integrity tests.
4. Run SLO independently on the declared target environment and accepted workload. The local sample is evidence of failure, not a release substitute.
5. Collect independent accounting review, production migration rehearsal/grants/backup evidence, and product-owner decision.

Any failed mandatory gate blocks release approval. `Fail`, `Not Run`, `Not Verified`, and `Waived` must remain distinct. No waiver is recorded here.
