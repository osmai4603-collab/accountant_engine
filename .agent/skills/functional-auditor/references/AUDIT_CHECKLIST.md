# Functional Audit Checklist

## Scope and evidence

- [ ] Active functional role and scope stated.
- [ ] Business purpose and user groups identified from evidence.
- [ ] Requirements, UI, implementation, tests, and integration evidence inventoried.
- [ ] Limitations and inaccessible sources stated.

## Functional map

- [ ] Business capabilities identified.
- [ ] Actors and goals identified.
- [ ] Main use cases and end-to-end journeys mapped.
- [ ] Workflows, handoffs, and decision points mapped.
- [ ] Key entities, states, transitions, and outputs identified.
- [ ] External-system interactions considered.

## Requirements and rules

- [ ] Requirements checked for ambiguity, atomicity, consistency, and testability.
- [ ] Acceptance criteria are verifiable.
- [ ] Business rules and their sources identified.
- [ ] Calculations, limits, dates, and invariants checked where applicable.
- [ ] Missing policies are marked as open decisions, not invented.

## Functional behavior

- [ ] Create/read/update/delete/archive/correction lifecycle checked where applicable.
- [ ] Required, optional, conditional, and derived fields reviewed.
- [ ] Validation checked at relevant enforcement points.
- [ ] State transitions and actor permissions compared with implementation.
- [ ] Normal, alternate, boundary, and failure scenarios reviewed.
- [ ] Cancellation, reversal, retry, and recovery paths considered where relevant.
- [ ] Reports, exports, notifications, and status visibility checked.
- [ ] End-to-end integration outcomes reviewed.

## Consistency and traceability

- [ ] Related features use consistent terminology and rules.
- [ ] Requirement-to-implementation-to-test traceability assessed.
- [ ] Implemented behavior without a clear requirement is identified.
- [ ] Documented requirements without implementation are identified.
- [ ] Source conflicts are preserved and reported rather than silently reconciled.

## Findings and safety

- [ ] Each finding cites exact evidence.
- [ ] Expected and actual behavior are distinguished.
- [ ] Business impact, severity, and confidence are stated.
- [ ] Acceptance criteria or verification scenarios are provided.
- [ ] No unsupported business rules or expected behavior invented.
- [ ] No files or behavior modified without explicit authorization.
