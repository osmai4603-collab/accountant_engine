# Run metadata — remediation continuation

- **Run date:** 2026-11-30 (Asia/Aden); host raw timestamps are UTC.
- **Base HEAD:** `640157fe0f0116f113acf32a240f4ec16d7803cb`.
- **Working tree:** pre-existing user documentation changes were present. This run added P2-04 fault-injection and real PostgreSQL failure tests, PostgreSQL fallback transaction reuse in `storage/postgres/masterdata.go`, the account-distribution diagnostic in `test/benchmark/p2_instrumented_test.go`, and evidence files. All outcomes are tied to the working tree plus the listed base HEAD, not represented as a clean committed candidate.
- **SHA-256:** `storage/postgres/masterdata.go` = `4b5314070a7ba17db1621090b931950dd3690e47f2ed76020902ff268eef7121`; `test/benchmark/p2_instrumented_test.go` = `7049e3c72e48a9150473f279f1ba12ade90d4bc1270a790cf3f0b7c9d07fd868`; `test/contract_parity/harness.go` = `28beb03715362b52076779662a9b298b85c10a6cdb3204e22f430f6eb96aad3c`; `test/contract_parity/p2_04_failure_retry_test.go` = `4f8a18e39ed72c827bb42fa1c29219884b2e69d3bf06c7cf42751344e5b911bc`; `test/contract_parity/p2_04_postgres_real_failures_test.go` = `017e6e20eba47eac107d1e4a115d5719f797bbcccac5d6059c58c339e79299ba`.
- **OS/architecture:** Pop!_OS, Linux amd64 (Ubuntu 24.04 base), kernel `7.2.6-76070206-generic`.
- **Go:** `go1.26.3 linux/amd64`.
- **PostgreSQL server:** `18.6 (Ubuntu 18.6-1.pgdg24.04+2)`, queried from `accounting_test`.
- **PostgreSQL client:** `pg_config 18.6`.
- **Visible resources:** 4 CPUs, approximately 15 GiB RAM.
- **Isolation:** benchmark and contract runs provisioned unique temporary schemas. The DR drill provisioned temporary test databases. Production was not contacted or migrated.
- **Target-spec status:** `docs/operations/PRODUCTION_TARGET_SPECIFICATION.md` is approved as a reference document only. PostgreSQL 16.x, performance goals, RPO/RTO and other values retain their `Proposed` or `Not Set` classifications. PostgreSQL 18.6 local test evidence does not promote those values.

## Commands and artifacts

| Check | Command / artifact |
|---|---|
| SLO load | `POSTING_SLO_WORKERS=16 POSTING_SLO_OPS=1000 go test -v ./test/benchmark -run '^TestPostingLatencySLO$' -count=1`; [`slo_baseline_640157.log`](slo_baseline_640157.log), [`slo_sample_640157.json`](slo_sample_640157.json) |
| SQL/lock trace | `POSTING_SLO_WORKERS=16 POSTING_SLO_OPS=300 go test -v ./test/benchmark -run '^TestP2PostingSQLTrace$' -count=1`; [`sqltrace_640157.log`](sqltrace_640157.log), [`posting_sql_trace_640157.json`](posting_sql_trace_640157.json) |
| P2-04 retries | `go test -v ./test/contract_parity -run '^TestP204' -count=1`; [`p2_04_timeout_connection_retry.log`](p2_04_timeout_connection_retry.log) |
| P2-04 concurrency/race | `go test -race -v ./test/contract_parity -run '^(TestP204.*|TestPhase7_ConcurrentReplayHasSingleEffect)$' -count=1`; [`race_p2_04_640157.log`](race_p2_04_640157.log) |
| DR restore | `go test -v ./test/dr -run '^TestDRDrill_FullRecovery$' -count=1`; [`dr_restore_640157.log`](dr_restore_640157.log) |
| Repository suite | `go test -p 1 ./... -count=1 -skip='^TestPostingLatencySLO$'`; [`full_repo_640157.log`](full_repo_640157.log) |
| Repository suite after account fallback change | `go test -p 1 ./... -count=1 -skip='^TestPostingLatencySLO$'`; [`full_repo_after_account_fallback.log`](full_repo_after_account_fallback.log) (PASS; local PostgreSQL 18.6; SLO run remains separate and failed) |
| Repository suite after real PostgreSQL failure tests | `go test -p 1 ./... -count=1 -skip='^TestPostingLatencySLO$'`; [`full_repo_after_real_failures.log`](full_repo_after_real_failures.log) (PASS; PostgreSQL 18.6; SLO run remains separate and failed) |
| Account distribution diagnostic | `POSTING_SLO_WORKERS=16 POSTING_SLO_OPS=300 go test -v ./test/benchmark -run '^TestP2PostingAccountDistributionProfile$' -count=1`; [`posting_account_distribution_640157.json`](posting_account_distribution_640157.json) (shared vs per-worker account pairs; diagnostic only) |
| CI race after account fallback change | `go test -race -p 1 ./storage/memory ./storage/postgres ./test/concurrency -count=1`; [`ci_race_after_account_fallback.log`](ci_race_after_account_fallback.log) (PASS) |
| External consumer after account fallback change | `cd test/external_consumer && go test -v ./... -count=1`; [`external_consumer_after_account_fallback.log`](external_consumer_after_account_fallback.log) (PASS; disposable PostgreSQL host journey included) |
| Real PostgreSQL timeout/connection loss | `go test -v ./test/contract_parity -run '^TestP204RealPostgres' -count=3`; [`p2_04_real_failures_count3.log`](p2_04_real_failures_count3.log) (PASS; lock-wait request deadline and `pg_terminate_backend` during blocked posting; no partial posting; same-key retry once) |
| CI race after real failure tests | `go test -race -p 1 ./storage/memory ./storage/postgres ./test/concurrency -count=1`; [`ci_race_after_real_failures.log`](ci_race_after_real_failures.log) (PASS) |
| External consumer after real failure tests | `cd test/external_consumer && go test -v ./... -count=1`; [`external_consumer_after_real_failures.log`](external_consumer_after_real_failures.log) (PASS) |

## GitHub-hosted CI status

Hosted workflows were not triggered for this working-tree candidate. The local `gh auth status` check reported the configured GitHub token invalid, and the code/evidence changes remain uncommitted. Triggering a run on remote `main` would not exercise these changes. Local workflow-equivalent checks are recorded above; they do not substitute for the hosted run.
| Static/API/architecture/integrity | `go vet ./...`; `./scripts/verify_architecture.sh`; `./scripts/check_api_compat.sh`; `./scripts/verify_integrity.sh`; logs in [`static/`](static/) |
