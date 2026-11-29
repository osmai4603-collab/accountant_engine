# Capability acceptance trace — 2026-11-30 (updated 2026-12-01)

This is a repository test trace, not a product certification. Latest technical evidence is tied to the current worktree source checksum manifest [`source_checksums_current.txt`](../evidence/2026-12-01-capability/source_checksums_current.txt) (SHA-256 `18bf2c241f9824bcac835a36335e7cfedeba1fbc27b07fa7f248e9a5d18e2ab7`). Full suite, race, API/architecture/static and PostgreSQL external-consumer results are recorded in [`EVIDENCE_REGISTER.md`](../evidence/2026-11-29-remediation/EVIDENCE_REGISTER.md). It remains evidence for repository tests, not release approval or IFRS/IAS certification.

| Capability | Acceptance scenario and evidence | Repository result | Remaining limit |
| --- | --- | --- | --- |
| Multi-Ledger | Two ledgers under one company; same idempotency key; post/reverse; only matching ledger's balances/reports/audit/event mappings; injected failure; RLS role; migration down/up count checks | Pass for tested repository scenarios on Memory and PostgreSQL; complete repository and race runs pass in current evidence; see [`ARD-P3-02`](../ard/ARD-P3-02-multiledger-postgres.md) | Production grants, target workload, migration rehearsal on representative data, independent accounting review and product-owner release approval not set |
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

`test/external_consumer` is a separate Go module and imports only public `pkg/api`, `pkg/sdk`, `pkg/spi`, and public adapters. Its PostgreSQL host journey now passes on a disposable PostgreSQL 16.15 instance: posting, reversal and final zero balance were observed. The run logs the current retry conflict taxonomy as `ErrConflict`; product approval of this taxonomy and compatibility against a formally selected release version remain `Not Verified`.

## Acceptance policy

`Tested` means repository automation passed. `Verified` is restricted to the exact scenario and adapter named in the evidence. `Supported` requires the target environment, operations/grants, product acceptance and required independent review. A passing unit or package test alone does not grant that status.
