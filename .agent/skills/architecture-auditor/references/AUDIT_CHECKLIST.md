# Architecture Audit Checklist

## Scope and evidence

- [ ] Repository boundaries and active role stated.
- [ ] Languages, frameworks, entry points, and runtime units identified from evidence.
- [ ] Source files inspected; names alone not treated as proof.
- [ ] Tests, manifests, schemas, migrations, and configuration inspected where relevant.
- [ ] Limitations and unverified assumptions stated.

## Architecture map

- [ ] Major components and responsibilities identified.
- [ ] Entry points, composition roots, and lifecycle inspected.
- [ ] Critical flows traced.
- [ ] Data stores and ownership boundaries identified.
- [ ] External interfaces and dependencies identified.
- [ ] Dependency direction and cycles reviewed.

## Design review

- [ ] Responsibility overlap and misplaced policies checked.
- [ ] Coupling types and cohesion reviewed.
- [ ] Abstractions and interfaces evaluated for real isolation.
- [ ] Domain boundaries applied only where appropriate.
- [ ] Integration contracts and failure semantics reviewed.
- [ ] Runtime initialization and shutdown reviewed.
- [ ] Reliability, security, and observability considered where relevant.
- [ ] Testability and architecture fitness assessed.
- [ ] Evolution and change impact considered.

## Finding quality

- [ ] Each material finding has exact evidence.
- [ ] Facts, interpretation, impact, and recommendation are separated.
- [ ] Confidence is stated.
- [ ] Counter-evidence and legitimate trade-offs considered.
- [ ] Severity reflects realistic impact.
- [ ] Recommendations address causes and include verification criteria.
- [ ] No unsupported production, performance, or runtime claims.

## Safe execution

- [ ] Audit-only unless explicit authorization exists.
- [ ] No code modified without authorization.
- [ ] Remediation risks and dependencies stated.
