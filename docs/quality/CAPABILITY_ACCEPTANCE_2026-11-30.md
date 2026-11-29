# Capability acceptance trace — 2026-11-30

This is a repository test trace, not a product certification. Evidence is tied to `e15acf4f57045009e15151a0799a600b55a3eac6` plus the worktree checksum manifest in `docs/evidence/2026-11-29-remediation/source_checksums_multiledger_2026-11-30.txt`. Full suite and external-consumer commands passed as recorded in `EVIDENCE_REGISTER.md`.

| Capability | Acceptance scenario and evidence | Repository result | Remaining limit |
| --- | --- | --- | --- |
| Multi-Ledger | Two ledgers under one company; same idempotency key; post/reverse; only matching ledger's balances/reports/audit/event mappings; injected failure; RLS role; migration down/up count checks | Pass: Memory and PostgreSQL tests; see [`ARD-P3-02`](../ard/ARD-P3-02-multiledger-postgres.md) | Production grants, target workload, migration rehearsal on representative data and product-owner release approval not set |
| Reporting | Reporting package tests and report reads in PostgreSQL suite | Repository tests pass | Business-specific report acceptance/sign-off not supplied |
| Reconciliation | Reconciliation package and external enterprise contracts | Repository tests pass | Independent product acceptance and production data scenarios not supplied |
| Consolidation | Consolidation package and external enterprise contracts | Repository tests pass | Intercompany policy and production acceptance criteria not supplied |
| Subledger AR/AP | Subledger package tests, reconciliation controls, public contracts | Repository tests pass | Qualified accounting/product review not supplied |
| Event ingestion | SDK/event ingestion tests and PostgreSQL event idempotency integration | Repository tests pass | Host delivery/retry and production grants/load profile not set |
| IFRS 9 | `go test ./modules/ifrs9/...` as part of full repository suite | Repository tests pass | No independent IFRS reviewer; no claim of IFRS compliance |
| IFRS 15 | `go test ./modules/ifrs15/...` as part of full repository suite | Repository tests pass | No independent IFRS reviewer; no claim of IFRS compliance |
| IFRS 16 | `go test ./modules/ifrs16/...` as part of full repository suite | Repository tests pass | No independent IFRS reviewer; no claim of IFRS compliance |
| IAS 12 | `go test ./modules/ias12/...` as part of full repository suite | Repository tests pass | No independent IAS reviewer; no claim of IAS compliance |

## Public external consumer contract

`test/external_consumer` is a separate Go module and imports only public `pkg/api`, `pkg/sdk`, `pkg/spi`, and the public Memory adapter. It exercises company/master data setup and the public SDK posting journey; enterprise tests cover cancellation, year-end closing, consolidation and other public contracts. The separate command passed on 2026-11-30. This proves the Memory public API journey only: a PostgreSQL external-host journey, PostgreSQL-specific retry behavior and release-version compatibility remain `Not Verified`.

## Acceptance policy

`Tested` means repository automation passed. `Verified` is restricted to the exact scenario and adapter named in the evidence. `Supported` requires the target environment, operations/grants, product acceptance and required independent review. A passing unit or package test alone does not grant that status.
