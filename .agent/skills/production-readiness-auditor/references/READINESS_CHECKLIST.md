# Production Readiness Audit Checklist

Mark each applicable item as VERIFIED, PARTIALLY VERIFIED, NOT VERIFIED, FAILED, or NOT APPLICABLE. Record evidence and date. Not verified is not a pass.

## Scope and ownership

- [ ] Release candidate and target environment identified.
- [ ] Deployment and operating model understood.
- [ ] Critical capabilities, dependencies, and data sensitivity identified.
- [ ] Product, technical, security, and operational owners identified where applicable.

## Software and testing

- [ ] Build is reproducible and dependencies are controlled.
- [ ] Runtime and platform versions are supported.
- [ ] Configuration is separated and validated.
- [ ] Error handling, resource lifecycle, and graceful shutdown reviewed.
- [ ] Critical requirements trace to successful tests.
- [ ] Relevant unit, integration, contract, end-to-end, negative, and regression tests passed.
- [ ] Skipped, flaky, or ignored tests reviewed.
- [ ] Acceptance evidence exists for critical capabilities.

## CI/CD and release

- [ ] Candidate artifact is traceable to tested source.
- [ ] Artifact and dependency integrity controls reviewed.
- [ ] Pipeline secrets and approvals are protected.
- [ ] Environment promotion is controlled.
- [ ] Deployment is repeatable and rehearsed.
- [ ] Health checks and post-deployment smoke tests exist.
- [ ] Rollback or containment is feasible and tested.
- [ ] Data migration compatibility and recovery are addressed.

## Infrastructure and security

- [ ] Environment separation and configuration reviewed.
- [ ] Capacity, quotas, storage, networking, and certificates checked.
- [ ] Availability and failure domains understood.
- [ ] Authentication, authorization, and least privilege verified.
- [ ] Secrets are protected and rotation is defined.
- [ ] Encryption and sensitive-data handling reviewed.
- [ ] Vulnerability findings and remediation reviewed.
- [ ] Audit logs and security response procedures exist where required.

## Data and recovery

- [ ] Data integrity constraints and transactional behavior reviewed.
- [ ] Migration and reconciliation plan tested.
- [ ] Backup scope, frequency, retention, and encryption verified.
- [ ] Restore exercise completed and recorded.
- [ ] RPO/RTO defined where required and supported by evidence.
- [ ] Disaster recovery dependencies and runbook reviewed.
- [ ] Retention, archival, and deletion requirements addressed.

## Reliability and observability

- [ ] Timeouts, retries, idempotency, and overload behavior reviewed.
- [ ] Queue/job failures and replay/dead-letter paths addressed.
- [ ] Critical service indicators and dashboards exist.
- [ ] Alerts are actionable, routed, and tested.
- [ ] Logs are useful, searchable, retained, and do not leak secrets/PII.
- [ ] Critical user journeys and dependencies are observable.
- [ ] Performance/load evidence matches expected workload.
- [ ] Capacity limits and scaling behavior are understood.

## Operations and launch

- [ ] Service ownership and escalation are explicit.
- [ ] Runbooks are current and actionable.
- [ ] Incident response and support coverage are ready.
- [ ] Maintenance, patching, credential, and certificate renewal are covered.
- [ ] Support handover and training are complete where needed.
- [ ] Release scope, approvals, and known issues are recorded.
- [ ] Communication and launch monitoring plan exists.
- [ ] Go/no-go authority and rollback decision criteria are explicit.
- [ ] Accepted risks have an owner, expiry, and compensating control.

## Verdict integrity

- [ ] Critical gates assessed before any overall verdict.
- [ ] Not verified controls are not counted as passes.
- [ ] Evidence applies to the exact release candidate and target environment.
- [ ] Repository review is not represented as live operational verification.
- [ ] GO / CONDITIONAL GO / NO-GO rationale is explicit.
