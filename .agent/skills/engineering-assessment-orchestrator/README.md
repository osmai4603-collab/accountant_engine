# engineering-assessment-orchestrator

A reusable, domain-neutral orchestration skill that coordinates four independent engineering audits:

- `documentation-auditor`
- `architecture-auditor`
- `functional-auditor`
- `production-readiness-auditor`

It preserves specialist independence, correlates findings, detects cross-discipline contradictions and dependencies, and produces a consolidated risk register, remediation roadmap, and overall engineering verdict.

## Install

Copy the `engineering-assessment-orchestrator` directory into the agent skills directory.

Example:

```text
.agent/
└── skills/
    ├── documentation-auditor/
    ├── architecture-auditor/
    ├── functional-auditor/
    ├── production-readiness-auditor/
    └── engineering-assessment-orchestrator/
        ├── SKILL.md
        └── references/
            ├── ORCHESTRATION_WORKFLOW.md
            └── CONSOLIDATED_REPORT_TEMPLATE.md
```

## Use

Invoke `engineering-assessment-orchestrator` and specify the project and baseline. The default mode is coordinated full assessment when all specialist skills are available. Otherwise, it must state which disciplines were not assessed.

For existing specialist reports, use synthesis-only mode.

## Overall verdicts

- `READY`
- `READY WITH CONDITIONS`
- `NOT READY`
- `INSUFFICIENT EVIDENCE`

The verdict is gate- and risk-based, never a simple average of specialist scores.

## Important

The orchestrator does not claim that specialist skills ran unless they were actually invoked. It does not invent evidence, silently resolve contradictions, or modify project files during audit-only work.
