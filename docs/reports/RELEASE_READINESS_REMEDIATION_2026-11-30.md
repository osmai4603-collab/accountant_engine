# Release readiness — remediation worktree, 2026-11-30

## Decision state

**NO-GO for production release.** This is an evidence summary, not the formal product-owner decision: the final GO/NO-GO authority and process have not been named. The implementation agent does not approve the release. No production database was migrated.

## Candidate identity and environment

- Base Git HEAD: `e15acf4f57045009e15151a0799a600b55a3eac6` (`main`). The changes are uncommitted; the `.git` directory is read-only in this workspace.
- Candidate worktree source manifest: `docs/evidence/2026-11-29-remediation/source_checksums_multiledger_2026-11-30.txt`.
- Verification environment: Linux/amd64, Go 1.26.3, PostgreSQL 16.15, matching PG16 utilities, 4 visible CPUs and about 15.5 GiB RAM.
- Production target Go, PostgreSQL, OS, resources and workload: **not set**.

## Gate results

| Area | Result | Evidence |
| --- | --- | --- |
| Repository suite excluding separately reported SLO | Pass with `go test -p 1 ./... -count=1`; serial package execution avoids PostgreSQL extension DDL races observed in parallel execution | `full_repo_multiledger_2026-11-30_final.log` |
| Memory/PostgreSQL Multi-Ledger parity, migration integrity, RLS, posting/reversal, ledger-scoped reports/balances/idempotency/audit, atomic failure | Pass on disposable PostgreSQL 16.15 and Memory | `ARD-P3-02-multiledger-postgres.md`, full-suite log |
| Race suite | Pass | `race_multiledger_2026-11-30.log` |
| API compatibility, architecture, vet, source integrity, external consumer | Pass; external-consumer proof currently exercises Memory, not a PostgreSQL host deployment | evidence logs |
| Performance SLO | **Fail**: 84.916 TPS, P50 182.145ms, P95 226.140ms, P99 259.292ms vs 1000 TPS / P50 <=15ms / P95 <=50ms | `performance_slo_multiledger_2026-11-30.log` |
| Production migration risk | Not verified: production data size and lock/disk impact unknown; migration transaction may block writes; app-role grants unknown. Rollback intentionally refuses secondary-ledger data. | `MULTI_LEDGER_POSTGRES_MIGRATION_PLAN.md` |
| Independent accounting review | Not run; qualified independent IFRS/IAS reviewer is required but not appointed | User governance decision and capability acceptance trace |
| DR/operations | Local DR suite passed; target RPO/RTO, production backup/restore environment, secrets/TLS and deployment grants are not set | full suite, target environment inventory |

## Required before a GO decision

1. Resolve P2 performance until the approved targets pass on a declared, representative target workload, or obtain an authorized exception under project policy.
2. Complete SQL round-trip/lock-wait analysis on representative data and fix any remaining bottlenecks without weakening accounting or isolation guarantees.
3. Appoint the independent IFRS/IAS reviewer and record their scope, findings and acceptance.
4. Name the authorized product/project owner and formal GO/NO-GO process.
5. Set production environment, supported versions, resources, role grants, workload, and RPO/RTO; rehearse backup/restore and migration lock duration against representative data.
6. Run the final gate on a clean, committed candidate and preserve its exact commit and evidence manifest.
