# RUN_METADATA — accounting engine remediation baseline

- Run ID: `RUN-20261129-REMEDIATION-P1`
- Recorded at: `2026-11-29T19:47:56Z`; primary full-suite run started approximately `2026-11-29T19:57Z` (UTC)
- Git commit: `e15acf4f57045009e15151a0799a600b55a3eac6`
- Branch: `main` (`ahead 2` of `origin/main`)
- Working tree before evidence creation: clean
- Source files at baseline and P2 SLO runs: unchanged from the commit above; documentation/evidence files were added during this remediation. `docs/reports/performance_samples.json` was updated by the SLO harness and retains the unprofiled P2-01 run; profiled output is kept separately.
- OS/architecture: Linux/amd64
- Go: `go1.26.3`
- PostgreSQL client/server available: `16.15`, `18.6` (server for test run will be an isolated local PostgreSQL 16 instance)
- CPU/memory visible to the environment: 4 CPUs; 16,274,776 kB RAM (~15.5 GiB)
- Test DB: disposable local PostgreSQL 16 cluster under `/tmp`, isolated socket/port; `pgcrypto` enabled in `public`
- SLO target: existing `1000 TPS`, `P50 <= 15ms`, `P95 <= 50ms`; no target changes authorized

## Multi-Ledger verification run (2026-11-30)

- Base Git HEAD remains `e15acf4f57045009e15151a0799a600b55a3eac6` (`main`); implementation changes are uncommitted because `.git` is read-only in this workspace.
- Source checksum manifest: `source_checksums_multiledger_2026-11-30.txt`, SHA-256 `a01c0e1bb631b5d5196074f275c1ca642a10b93b9b62fe2ed6ebc69b95428013`.
- Environment: Linux/amd64; Go 1.26.3; disposable PostgreSQL server 16.15 with matching PostgreSQL 16.15 client utilities; 4 visible CPUs; approximately 15.5 GiB RAM.
- Full repository suite (excluding the separately run SLO test), storage Memory/PostgreSQL race tests, independent external-consumer tests, vet, architecture, source-integrity, and API compatibility passed. See `EVIDENCE_REGISTER.md` and per-run logs.
- Current-source SLO failed: 84.916 TPS, P50 182.145ms, P95 226.140ms, P99 259.292ms. Target remains 1000 TPS, P50 <=15ms, P95 <=50ms.
- Full repository suite passed with package execution serialized (`go test -p 1 ./...`) to avoid shared PostgreSQL extension DDL races. The parallel attempt and failure are retained separately.
- No production migration performed. Production PostgreSQL version, OS, resources, load profile and role grants remain unset/unverified.

## Commands planned

- `POSTGRES_URL=<isolated PostgreSQL 16> go test ./... -count=1 -skip='^TestPostingLatencySLO$'`
- `cd test/external_consumer && GOCACHE=/tmp/accountant_engine_remediation_gocache go test ./... -count=1`
- `go test -race ./internal/kernel/... ./test/concurrency/... -count=1`
- `go test ./internal/kernel/... -shuffle=on -count=10`
- `./scripts/verify_architecture.sh`
- `./scripts/check_api_compat.sh`
- `go vet ./...`
- `./scripts/verify_integrity.sh`
- SLO benchmark, when PG test environment is available and after baseline gate; its result remains separate from full suite.

A result is valid only for this commit and environment. Prior-head evidence is not inherited.

## Candidate freeze for full plan execution (2026-11-30)

- Freeze commit: `ecd2ac2be7559a241534d3cc0c83887e038b8ec6` (`chore(remediation): freeze candidate source for plan execution`); working tree clean immediately after the commit.
- Plan governance commit: `0bd8fc8` (`docs(plan): record active parallel workstream ownership`); earlier plan-decision commit `178fd87`.
- User decisions (`CHG-005`): all previously conflicting capabilities are in scope but require acceptance evidence before `Supported`; GitHub Actions is the CI platform for `P5`; SLO targets remain `1000 TPS / P50<=15ms / P95<=50ms`.
- Still pending from the product owner: target-environment specification (Go, PostgreSQL, OS/architecture, resources, workload, RPO/RTO), name/credential of the independent IFRS/IAS reviewer, and name of the GO/NO-GO release authority.
- Parallel workstreams started on the freeze commit with exclusive file ownership; each writes to its own dated evidence directory and is merged here only after completion. Local PostgreSQL measurements during these streams are provisional and cannot close `P2-05`, `P6-01`, or any release gate.
