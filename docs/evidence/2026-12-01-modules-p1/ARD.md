# P1 standard profile and IAS 12 correction evidence

- **Run ID:** `modules-p1-profile-config-2026-12-01`
- **Date:** 2026-12-01
- **Implementation repository:** `accountant_engine`, baseline commit `0f1f04dec6c4cfc6d15e0b018203ed76c19ac3e2`.
- **Scope:** Continue P1/P5 work only in the user's primary repository. No implementation changes are retained in `accounting_engine`; its pre-existing worktree changes are preserved.

## Findings and changes

- The primary repository already had host profile configuration hooks and guards capabilities until a profile is configured. Added `StandardProfileConfig.Validate()` so callers can explicitly validate edition, amendments, ISO effective date, and jurisdiction before applying configuration.
- Corrected IAS 12's `LossCarryforwardNet`: it now reports the amount actually used against taxable profit, rather than the possibly larger amount requested by the caller.
- Added a regression test for capping loss carryforward and a shared profile-config validation test.

## Verification

- Primary repository full `go test ./... -count=1`: **PASS**, output: [`accountant_engine_full_suite.log`](../2026-12-01-modules-baseline/accountant_engine_full_suite.log).
- Focused `go test ./pkg/spi/standards/... ./modules/ias12/... -count=1`: **PASS**.
- Primary `scripts/verify_architecture.sh`: **PASS**.
- Primary `scripts/check_api_compat.sh`: **PASS**.
- Primary `go vet ./modules/... ./pkg/spi/standards/...`: **PASS**.
- Primary `go test -race ./modules/... ./pkg/spi/standards/... -count=1`: **PASS**.
- Primary `scripts/check_coverage.sh`: **PASS**, fresh full-suite coverage was 91.4% against the 80% minimum; output: [`coverage.log`](./coverage.log).
- Primary `git diff --check`: **PASS**.

## Out-of-scope target investigation

- Earlier exploration in `accounting_engine` found two failures in that separate repository (a panic in its different Money implementation and an AR/AP decimal replay error), plus an outdated API snapshot.
- Those issues are **not present in the user's repository full-suite run**, and no fixes or compatibility snapshot changes were retained there after the user clarified the required implementation repository.
- `accounting_engine` remains with only the pre-existing changes that were present before this task: modified `docs/README.md` and untracked `docs/analysis/`.

## Remaining gates

- The paragraph map is preliminary; a host-approved standard edition, amendment set, effective date, and jurisdiction remain required.
- There is no independent accounting/tax reviewer sign-off, production PostgreSQL migration rehearsal, recovery/performance evidence, or release approval.
- These are external gates; code tests cannot certify them.
