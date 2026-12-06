# functional-auditor

Reusable, domain-neutral skill for evidence-based functional reviews of software systems and products.

## Install

Copy the `functional-auditor` directory into the skills directory supported by your agent environment.

For a workspace using `.agent/skills/`:

```text
.agent/
└── skills/
    └── functional-auditor/
        ├── SKILL.md
        └── references/
            ├── AUDIT_CHECKLIST.md
            └── REPORT_TEMPLATE.md
```

## Use

Invoke `functional-auditor`, select a role if needed, and specify the product, business capabilities, or repository scope. The default mode is audit-only and does not modify files.

## Portability

The skill does not assume a specific industry, business domain, project name, language, framework, database, or documentation structure. It discovers the functional model from the available sources and reports missing business decisions instead of inventing them.
