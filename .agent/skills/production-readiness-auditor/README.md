# production-readiness-auditor

Reusable, technology-neutral agent skill for assessing software production readiness and sustained operational readiness.

## Install

Copy the `production-readiness-auditor` directory into the skills directory supported by your agent environment.

For `.agent/skills/`:

```text
.agent/
└── skills/
    └── production-readiness-auditor/
        ├── SKILL.md
        └── references/
            ├── AUDIT_CHECKLIST.md
            ├── READINESS_CHECKLIST.md
            └── REPORT_TEMPLATE.md
```

## Use

Invoke `production-readiness-auditor`, identify the release candidate and target environment, and specify a focused role if required. The default is an assessment-only review and does not modify files or environments.

The skill returns a GO, CONDITIONAL GO, or NO-GO verdict based on applicable release gates and evidence. It distinguishes verified controls from failed and unverified controls.

## Portability

The skill does not assume a particular project, industry, language, framework, database, cloud provider, or deployment style. It adapts the assessment to the actual system, risk, data sensitivity, and operating model.

## Important limitation

A repository-only assessment cannot prove live production availability, real-world capacity, restore success, monitoring effectiveness, or operational readiness. Such controls require current environment evidence, executed tests, or rehearsals.
