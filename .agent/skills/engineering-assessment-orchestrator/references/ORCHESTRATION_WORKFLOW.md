# Orchestration Workflow

## Recommended sequence

1. Scope and baseline
2. Shared evidence map
3. Independent documentation audit
4. Independent architecture audit
5. Independent functional audit
6. Independent production-readiness audit
7. Normalize findings while preserving source IDs
8. Correlate duplicates, dependencies, contradictions, and systemic patterns
9. Assess each dimension independently
10. Create dependency-aware remediation plan
11. Issue an evidence-based overall verdict
12. Define reassessment and closure evidence

## Independence safeguards

- Specialist reviews use the same declared baseline where possible.
- One specialist's conclusion must not predetermine another's.
- The orchestrator does not silently rewrite specialist findings.
- Conflicting evidence is recorded and evaluated for authority, freshness, and scope.
- Unresolved conflicts remain visible in the final report.

## Minimum correlation record

| Field | Description |
| --- | --- |
| Consolidated ID | ENG-001, ENG-002, etc. |
| Origin IDs | Original specialist finding identifiers |
| Root cause | Shared underlying cause, if demonstrated |
| Relationship | Duplicate / related / dependency / contradiction |
| Priority | P0 / P1 / P2 / P3 |
| Confidence | High / Medium / Low |
| Evidence | Exact paths, lines, tests, reports, or environment records |
| Resolution | Merged, separate, unresolved, or requires validation |
| Closure evidence | What must be demonstrated to close the issue |
