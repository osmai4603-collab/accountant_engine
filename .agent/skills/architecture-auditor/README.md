# architecture-auditor

Reusable, technology-neutral skill for independent software architecture reviews.

## Install

Copy the `architecture-auditor` directory into the skill directory supported by your agent environment.

For `.agent/skills/`:

```text
.agent/
└── skills/
    └── architecture-auditor/
        ├── SKILL.md
        └── references/
            ├── AUDIT_CHECKLIST.md
            └── REPORT_TEMPLATE.md
```

## Use

Invoke `architecture-auditor`, specify a role if needed, and ask for an evidence-based review. The default is audit-only and does not modify code.

## Portability

The skill makes no assumptions about project name, industry, language, framework, deployment platform, or architectural style. It discovers the architecture from the available repository evidence.
