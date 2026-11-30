# Production Target Specification — Accounting Engine

| Field | Value |
| --- | --- |
| Document ID | AE-OPS-TARGET-001 |
| Version | 0.1.1 |
| Assessment cutoff | 2026-11-30 |
| Status | **Approved reference document only**; production configuration remains partly proposed or not set, and this approval does not grant production readiness or release GO |
| Scope | Target deployment decisions and unresolved production requirements |

## 1. Purpose and status

This document records the target-environment decisions supplied by the
requesting user and separates them from facts observed in the repository. It
is approved as the working record for production target parameters; values
marked `Proposed` or `Not Set` retain those statuses until separately decided
and approved. This document does not certify production readiness, establish
an SLA, or grant a release GO.

### Document approval record

| Field | Record |
| --- | --- |
| Decision | Approved as a target specification / decision record |
| Approval date | 2026-11-30 |
| Approval source | User instruction in this conversation |
| Approver name / organizational title | `Not Set` pending explicit provision |
| Scope | Approval of this reference document only, including its stated proposals and open items; not production readiness or release authorization |

The accounting engine is an embeddable Go kernel. Its host application owns
deployment and operational concerns not implemented by the engine. A future
service wrapper is outside this target specification.

### Status vocabulary

| Status | Meaning |
| --- | --- |
| `Measured` | A value was observed in a named run and environment; it is not automatically a target. |
| `Verified` | A requirement was tested against an identified criterion and scope. |
| `Proposed` | A candidate target or baseline awaits explicit approval. |
| `Not Set` | No target or decision has been supplied. |

No production environment parameter in this document is `Verified`.

## 2. Deployment boundary and integration

| Parameter | Decision | Status | Source / notes |
| --- | --- | --- | --- |
| Deployment model | Managed by the host application; provider and topology are undecided. On-premises, private/public cloud, and hybrid remain possible. | `Not Set` | Initial owner decision, 2026-11-30. Do not infer a provider or region from development infrastructure. |
| Engine integration | Go library embedded in the host application's process, integrated through the public Go SDK/API. | Owner decision | See [SDK overview](../architecture/SDK_OVERVIEW.md) and [target kernel architecture](../architecture/TARGET_ACCOUNTING_KERNEL.md). |
| Independent HTTP/gRPC service | Not part of the current production target. A future wrapper would require a separate decision and specification. | Owner decision | The engine is an embedded library; the host owns its API and service boundary. |
| Host responsibilities | API, authentication, authorization, business workflows, deployment lifecycle, and hosting operations. | Owner decision | Infrastructure-dependent requirements remain for the host deployment specification. |

## 3. Runtime and platform

| Parameter | Repository / CI evidence | Target decision | Status |
| --- | --- | --- | --- |
| Go version | [`go.mod`](../../go.mod) declares `go 1.26.0` and `toolchain go1.26.3`; CI selects Go `1.26.3` in [accounting-engine-ci.yml](../../.github/workflows/accounting-engine-ci.yml). | Go `1.26.3` is the proposed reproducible build/CI baseline. This does not require the host to run a separate Go runtime. | `Proposed` |
| OS and architecture | CI selects `ubuntu-24.04`; recorded local verification is `Linux/amd64`. | Production support matrix is undecided. `Linux/amd64` may be the first production-validation platform, subject to approval. Do not claim support for Windows, Linux/arm64, or other platforms without platform-specific verification. | `Not Set` (validation candidate: `Proposed`) |
| PostgreSQL | CI uses `postgres:16.15` in [accounting-engine-ci.yml](../../.github/workflows/accounting-engine-ci.yml); local test records also use PostgreSQL 16.15. | PostgreSQL 16.x is the proposed initial validation baseline, not a production requirement. Provider, topology, exact version, and upgrade policy are undecided. PostgreSQL 18 is not an approved target. | `Proposed` validation baseline; production `Not Set` |
| CPU, memory, storage, IOPS | A local run recorded 4 visible CPUs and approximately 15.5 GiB RAM in [RUN_METADATA.md](../evidence/2026-11-29-remediation/RUN_METADATA.md). This describes that test environment only. | Production resource sizing and minimums are undecided; the local machine is not a sizing recommendation. | `Not Set` |

The host application's Go build compatibility and runtime lifecycle must be
validated as part of the host integration. Go 1.26.3 is not a separately
installed production runtime requirement for an embedded library.

## 4. Workload, capacity, and performance

### Production capacity

The production workload profile is `Not Set`. The owner or product/system
stakeholders must define or measure:

- Normal and peak posting TPS and concurrent posting operations.
- Average and maximum journal-entry line counts.
- Posting-to-reporting read/write ratio and reporting query complexity.
- Number of companies and ledgers.
- Initial database size, growth rate, and retention period.
- Data shape and representative workload mix for capacity tests.

The existing harness runs 16 workers and 1,000 posting operations with
two-line entries. This is a test scenario, not an estimate of production
capacity.

### Performance targets and evidence

| Item | Value | Status / interpretation |
| --- | ---: | --- |
| Throughput target | `1,000 TPS` | `Proposed`; not an approved production SLO or release gate. |
| Median latency target | `P50 ≤ 15 ms` | `Proposed`; not an approved production SLO or release gate. |
| Tail latency target | `P95 ≤ 50 ms` | `Proposed`; not an approved production SLO or release gate. |
| Local R5 result | `149.570 TPS`, `P50 90.735 ms`, `P95 191.352 ms` | `Measured` local result reported in [PERFORMANCE_REMEDIATION_v2.2_2026-11-29.md](../reports/PERFORMANCE_REMEDIATION_v2.2_2026-11-29.md). The run used `synchronous_commit = off` temporarily; it is not a production durability configuration and did not meet the stated targets. |
| Later pre-cutoff remediation result | `84.916 TPS`, `P50 182.145 ms`, `P95 226.140 ms`, `P99 259.292 ms` | `Measured` result in the [2026-11-30 release-readiness report](../reports/RELEASE_READINESS_REMEDIATION_2026-11-30.md) and [benchmark log](../evidence/2026-11-29-remediation/performance_slo_multiledger_2026-11-30.log). The recorded run time is 2026-11-29 22:13:59 UTC; source commit/environment differ from any future candidate, and the targets were not met. |

The pre-cutoff readings belong to separate runs and must not be combined into
one baseline or extrapolated to production. In particular, the R5 result's
temporary `synchronous_commit = off` setting prevents treating it as evidence
for production durability. A production SLO requires an approved production-
like environment, representative workload and dataset, reproducible protocol,
preserved run metadata, and explicit owner approval. The repository's
[SLO framework](../references/accounting_engine_service_level_performance_framework.md)
also distinguishes proposed targets from approved SLOs.

No availability objective, service hours, maintenance window, acceptable
planned downtime, error budget, or SLA has been approved. Availability depends
primarily on the host application's operating environment.

## 5. Recovery, durability, and security

| Parameter | Decision | Status / required clarification |
| --- | --- | --- |
| Accounting integrity requirement | A successfully committed accounting transaction must not be lost or corrupted. This is a correctness objective for the accounting system. | Required integrity objective; not by itself proof of infrastructure-level zero data loss. |
| Infrastructure RPO | `RPO = 0` is a proposed infrastructure recovery objective: no successfully committed accounting transaction is lost within a defined failure scope. | `Proposed`, not verified as a production guarantee. Define covered failures (database, infrastructure, operator error, backup recovery), commit/durability semantics, WAL archiving, PITR, and acceptable trade-offs. |
| RTO | No production RTO is approved. `RTO ≤ 30 seconds` may be used as a provisional planning/validation target, subject to explicit approval and realistic recovery exercises. | Production `Not Set`; provisional planning target `Proposed`. |
| Runbook's `< 5 seconds` | The disaster-recovery runbook separately mentions `< 5 seconds` for its automated drill, while the success criteria specify `RTO ≤ 30 seconds`. | Unapproved test-specific target; scope and evidence must be clarified. It does not resolve or override the production RTO. See [disaster recovery runbook](runbooks/disaster_recovery_runbook.md) and [success criteria](../rules/ACCOUNTING_ENGINE_SUCCESS_CRITERIA.md). |
| Backups / WAL / PITR | Backup frequency, retention, WAL archiving, PITR, and restoration validation policy are not selected. | `Not Set`; host/infrastructure owner decision, with operations/DBA review. |
| Encryption and secrets | Encryption in transit, encryption at rest, backup protection, key/secret ownership, and rotation policy are not selected. | `Not Set`; host/infrastructure owner decision. |
| HA and replication | Availability topology, replication mode, failure domains, and cross-region recovery are not selected. | `Not Set`; host/infrastructure owner decision. |
| Data residency | Geography and regulatory residency requirements are not selected. | `Not Set`; product owner/customer/legal decision as applicable. |

RPO and RTO must be validated by recovery exercises under the declared failure
scope. A written runbook or a result from a local disposable database is not
proof that a production target is met. The runbook's RPO/RTO and the
quality/release records contain different scopes and historical states; this
specification records the owner's current decision without rewriting those
records.

## 6. Approval and governance

| Approval role | Responsibility | Current status |
| --- | --- | --- |
| Project/Product Owner | Approves target specification and has final production GO/NO-GO authority. | Reference document approval recorded by user instruction on 2026-11-30; approver's name/title and organizational role are `Not Set`. Production GO/NO-GO authority and process remain `Not Set`. |
| Independent Accounting Reviewer | Qualified independent IFRS/IAS review. | Role required; reviewer and review scope `Not Set`. |
| Engineering/Architecture Reviewer | Technical and architectural acceptance. | Role required; individual/process `Not Set`. |
| Operations/DBA Reviewer | Infrastructure, database, backup, and recovery acceptance. | Role required; individual/process `Not Set`. |

The implementation agent cannot approve its own production readiness. Passing
repository tests or approving this initial specification does not itself
authorize a production release.

## 7. Evidence chronology and cutoff

The assessment cutoff is **2026-11-30**. Evidence is classified by both its
source artifact date and the run timestamp, where available:

| Evidence | Chronology treatment |
| --- | --- |
| Repository settings and CI configuration present by the cutoff | Evidence of development/verification configuration only; not production approval. |
| R5 performance report dated 2026-11-29 | Pre-cutoff local measurement; retain its stated temporary database setting and limitations. |
| Remediation report dated 2026-11-30 with benchmark run recorded at 2026-11-29 22:13:59 UTC | Pre-cutoff source reporting a separate failed local SLO run; do not merge its result with R5. |
| Files/artifacts dated after 2026-11-30 | Post-cutoff evidence; exclude from claims about the state at this cutoff unless separately assessed and labeled. |
| `TARGET_ENVIRONMENT_INVENTORY_2026-11-29.md` | Filename date conflicts with its internal 2026-12-01 update. Treat its 2026-12-01 assertions as post-cutoff, not as evidence of the 2026-11-30 state. |

Original timestamps and artifact names are preserved. No historical evidence
has been edited to make the chronology consistent.

## 8. Decisions still required

These are deliberately `Not Set`; they should be decided by the responsible
owner rather than inferred from the repository:

1. Hosting provider/model, region, and production topology.
2. Approved OS/architecture support matrix and production build baseline.
3. Production PostgreSQL version/provider/topology and upgrade policy.
4. Capacity profile, dataset, retention, and representative workload.
5. Whether the proposed performance objectives become approved SLOs, plus
   benchmark protocol and any availability/error-budget requirements.
6. Availability target, service hours, and maintenance policy.
7. RPO failure scope and supporting durability/backup/PITR design.
8. Approved RTO, explicitly resolving the `< 5 seconds` versus `≤ 30 seconds`
   documentation discrepancy.
9. Backup, security, data-residency, HA, and cross-region policies.
10. Named approvers and the formal review and GO/NO-GO procedure.

## 9. Conditions to advance proposed values

For each production value, record the approving owner, decision date, scope,
source, and any conditions. Promote a value from `Proposed` to `Verified` only
when evidence demonstrates that the defined criterion is met in the declared
target environment or an explicitly approved equivalent. Performance and
recovery results must include the tested commit, configuration, workload,
dataset, run protocol, raw results, and reproducible evidence location.

## 10. Change history

| Version | Date | Change | Approval |
| --- | --- | --- | --- |
| 0.1.0 | 2026-11-30 | Initial specification from owner decisions; production parameters remain partly proposed or not set. | Initial owner decisions recorded; formal production approval not granted. |
| 0.1.1 | 2026-11-30 | Recorded approval of this document as the authoritative reference for production targets and operational decisions; clarified approval scope, added the approval record, and preserved all `Proposed`/`Not Set` values and open decisions. No production requirements or readiness criteria were changed. | User instruction in this conversation; approver's name and organizational title remain `Not Set`. Document approval only; no production readiness or release GO. |
