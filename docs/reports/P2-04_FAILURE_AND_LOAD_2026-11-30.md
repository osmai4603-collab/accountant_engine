# P2-04 — Local load, retry, timeout, and recovery evidence

- **Run date:** 2026-11-30 (Asia/Aden); raw Go timestamps are UTC.
- **Source base:** `640157fe0f0116f113acf32a240f4ec16d7803cb`.
- **Working-tree addition:** `test/contract_parity/p2_04_failure_retry_test.go`, SHA-256 `4f8a18e39ed72c827bb42fa1c29219884b2e69d3bf06c7cf42751344e5b911bc`.
- **Performance working-tree changes:** `storage/postgres/masterdata.go` (SHA-256 `4b5314070a7ba17db1621090b931950dd3690e47f2ed76020902ff268eef7121`) reuses the current transaction for the account-version fallback; `test/benchmark/p2_instrumented_test.go` (SHA-256 `7049e3c72e48a9150473f279f1ba12ade90d4bc1270a790cf3f0b7c9d07fd868`) adds the account-distribution diagnostic.
- **Environment:** Pop!_OS / Linux amd64, Go 1.26.3, local PostgreSQL server 18.6, four visible CPUs, about 15 GiB RAM. The approved reference document lists PostgreSQL 16.x only as a proposed validation baseline; this run used PostgreSQL 18.6 and is not production-target evidence.
- **Database scope:** local `accounting_test` only. Benchmark and contract tests used temporary schemas; the DR drill created and removed temporary test databases. No production database was used.
- **Status:** diagnostic evidence only. P2-03 remains open because the SLO sample failed. P2-04 is partially complete and remains open; these results do not close it.

## Load result

`POSTING_SLO_WORKERS=16 POSTING_SLO_OPS=1000 go test -v ./test/benchmark -run '^TestPostingLatencySLO$' -count=1` completed all 1,000 operations with no request errors. It measured:

| TPS | P50 | P95 | P99 | Duration |
|---:|---:|---:|---:|---:|
| 156.214 | 92.874 ms | 136.108 ms | 237.951 ms | 6.401 s |

The run did not meet the plan's working measurement goals of 1,000 TPS / P50 15 ms / P95 50 ms. The approved reference document still classifies those values as `Proposed`; this local measurement does not make them approved production SLOs. It used the existing 16-worker, two-line fixture and repeated the same journal/account pair; this is a synthetic local workload, not a production workload. Preserve its raw outputs in [`slo_baseline_640157.log`](../evidence/2026-11-30-remediation-resume/slo_baseline_640157.log) and [`slo_sample_640157.json`](../evidence/2026-11-30-remediation-resume/slo_sample_640157.json).

## Diagnostic optimization and workload profile

After the SQL trace identified an account-version fallback that opened a second unit of work, `GetAccountAsOf` was changed to perform that fallback lookup using its existing tenant-scoped transaction. This reduced the instrumented trace from 77 to 71 SQL round trips per posting (23,100 to 21,300 over 300 postings). The separate uninstrumented 1,000-operation follow-up still failed: 150.997 TPS, P50 94.703 ms, P95 153.218 ms, P99 270.083 ms. These are single runs on a local test DB, so they do not establish a regression or a useful SLO improvement. Evidence: [`slo_after_account_fallback.log`](../evidence/2026-11-30-remediation-resume/slo_after_account_fallback.log), [`slo_sample_after_account_fallback.json`](../evidence/2026-11-30-remediation-resume/slo_sample_after_account_fallback.json), and [`posting_sql_trace_640157_after_account_fallback.json`](../evidence/2026-11-30-remediation-resume/posting_sql_trace_640157_after_account_fallback.json).

A new 300-operation diagnostic held company, journal, worker count (16), and line count constant while comparing one shared account pair with one pair per worker. The latest captured run on PostgreSQL 18.6 measured shared accounts at 93.401 TPS / P50 139.174 ms / P95 356.647 ms / P99 408.409 ms; per-worker accounts measured 215.032 TPS / P50 69.644 ms / P95 101.743 ms / P99 133.455 ms. Both measured 71 SQL round trips per posting. Earlier executions varied, so this single instrumented comparison is a signal that shared-account contention may materially affect this synthetic fixture, not a causal estimate or a production workload definition. It has no lock sampling and neither case meets the SLO. Raw result: [`posting_account_distribution_640157.json`](../evidence/2026-11-30-remediation-resume/posting_account_distribution_640157.json).

## SQL and lock trace

The separate instrumented 300-operation run measured 129.807 TPS, P50 113.183 ms, P95 209.962 ms, and P99 377.354 ms. Instrumentation changes timings, so these percentiles are not combined with the uninstrumented load result. It recorded 23,100 SQL trace round trips (77 per posting), 2,524 lock-wait observations sampled every 10 ms (2,516 advisory, 7 transaction-id, 1 relation extension), at most 14 simultaneous waiters, zero deadlocks, and zero temporary files/bytes. These waits were observed while the synthetic workload reused the same accounts. See [`posting_sql_trace_640157.json`](../evidence/2026-11-30-remediation-resume/posting_sql_trace_640157.json) and the raw [`sqltrace_640157.log`](../evidence/2026-11-30-remediation-resume/sqltrace_640157.log).

## Failure and retry results

The new P2-04 contract tests passed against both Memory and PostgreSQL:

- A fault-injected deadline at the pre-commit boundary left no entry, balance movement, or durable idempotency claim; retrying the same commit succeeded once.
- A fault-injected TCP response loss after commit was resolved by retrying the same idempotency key; the stored entry was returned and the balance remained exactly 100.
- Existing concurrent same-key replay coverage also ran in the repository suite and preserved a single balance effect.
- Focused race-detector run covering both new P2-04 cases and concurrent replay passed on Memory and PostgreSQL; see [`race_p2_04_640157.log`](../evidence/2026-11-30-remediation-resume/race_p2_04_640157.log).

The timeout and connection failures are deterministic fault injections at transaction boundaries. They are not a live network interruption or a PostgreSQL lock-timeout exercise. See [`p2_04_timeout_connection_retry.log`](../evidence/2026-11-30-remediation-resume/p2_04_timeout_connection_retry.log).

The follow-up adds two real PostgreSQL failure cases and repeats each three times. One holds the exact transaction advisory locks used by posting until the request's 250 ms context deadline expires; it verifies the transaction left no entry, balance movement, or idempotency claim, then retries successfully. The second holds those locks, observes the posting backend waiting in `pg_stat_activity`, and uses PostgreSQL `pg_terminate_backend` to close that active server connection. The client receives an error; the test verifies there was no partial posting or idempotency claim, then retries the same key and confirms one posted row and a 100 balance. All six executions passed: [`p2_04_real_failures_count3.log`](../evidence/2026-11-30-remediation-resume/p2_04_real_failures_count3.log); test source: [`p2_04_postgres_real_failures_test.go`](../../test/contract_parity/p2_04_postgres_real_failures_test.go).

This exercises a real lock-wait deadline and server-side connection termination before commit. It does not simulate packet loss between client and server or loss of the commit acknowledgment after PostgreSQL has committed; the after-commit unknown-outcome case remains covered by deterministic fault injection, not a network proxy.

## Local restore and broader suite

The disposable-database DR drill passed: `pg_dump` produced 291,861 bytes in 348 ms; restored snapshot counts and checksum matched; three restored entries balanced; audit checkpoint and chain verified; idempotent replay did not add a posting; posting resumed and sequences were contiguous. Restore-to-verified time was 1.107 s and the drill observed zero loss from its snapshot. This is not a production RPO/RTO guarantee and does not resolve the documented `<5 s` versus `≤30 s` RTO discrepancy. See [`dr_restore_640157.log`](../evidence/2026-11-30-remediation-resume/dr_restore_640157.log).

`POSTGRES_URL=<local-test-db> go test -p 1 ./... -count=1 -skip='^TestPostingLatencySLO$'` passed after adding the real failure tests; the excluded SLO benchmark remains a separate failed run. See [`full_repo_after_real_failures.log`](../evidence/2026-11-30-remediation-resume/full_repo_after_real_failures.log). The CI race command also passed for Memory, PostgreSQL, and concurrency packages: [`ci_race_after_real_failures.log`](../evidence/2026-11-30-remediation-resume/ci_race_after_real_failures.log). The external consumer, `go vet`, architecture, API compatibility, and source integrity checks passed; logs are [`external_consumer_after_real_failures.log`](../evidence/2026-11-30-remediation-resume/external_consumer_after_real_failures.log) and in [`static/`](../evidence/2026-11-30-remediation-resume/static/).

GitHub-hosted CI was not run. The configured `gh` account currently has an invalid authentication token, and the tested changes are still only in the local working tree, so a hosted run would not verify this candidate.

## Remaining P2-04 work

- Repeat against an explicitly approved validation environment and representative workload/data profile.
- Add a network-path interruption around the commit acknowledgment (the real termination case here kills the backend before commit); verify retry classification, no duplicate posting, balances, p95/p99, lock waits, and deadlocks.
- Keep P2-04 open until those remaining cases and its dependency P2-03 are complete.
