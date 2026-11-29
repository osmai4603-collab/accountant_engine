// Package external_consumer: Black-box consumer proving that public pkg/* APIs are sufficient for embedding.
//
// Import charter: must never import internal/*. The Memory and PostgreSQL
// adapter packages are public host integration entry points and may be imported
// to provide storage ports; no adapter private extension is used. The
// PostgreSQL journey runs against a disposable, uniquely named database created
// through a separate admin connection.
//
// Baseline: AE-PLAN-STEP-P0 / P0-02, NEW_PROJECT_STRUCTURE.md,
// ARCHITECTURAL_PRINCIPLES_CHARTER.md; remediation path P3-04 (CHG-005).
package externalconsumer
