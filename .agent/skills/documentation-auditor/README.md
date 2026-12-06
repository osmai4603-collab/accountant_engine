# documentation-auditor

A reusable, domain-neutral agent skill for auditing documentation collections.

## Install

Copy the `documentation-auditor` directory into the skill directory supported by your agent environment.

For a workspace using `.agent/skills/`:

```text
.agent/
└── skills/
    └── documentation-auditor/
        ├── SKILL.md
        └── references/
            ├── AUDIT_CHECKLIST.md
            └── REPORT_TEMPLATE.md
```

If your agent environment uses a different skills directory, place the folder there. The skill's audit logic does not depend on `.agent/skills/`.

## Use

Invoke `documentation-auditor` and specify the desired role, scope, and whether the task is audit-only or authorized remediation. By default it performs an audit and does not modify files.

## Portability

The skill does not assume a specific repository, product, language, framework, architecture, industry, or documentation folder name. It selects validation evidence appropriate to the workspace and reports limitations when evidence is unavailable.
