# سجل الأدلة الموحد — remediation

- Run ID: `RUN-20261129-REMEDIATION-P1`
- Commit المرجعي: `e15acf4f57045009e15151a0799a600b55a3eac6`
- تاريخ السجل: `2026-11-29`

## الحقول

`ID` يعرّف الدليل؛ `المعيار` يربطه بقبول الخطة؛ `المصدر/الأمر` يحدد طريقة الإنتاج؛ `commit` و`البيئة` يحددان صلاحية النتيجة؛ `النتيجة` إحدى Pass/Fail/Not Run/Not Verified/Waived؛ `المخرج` مسار قابل للمراجعة؛ `المالك` مسؤول إعادة الإنتاج. لا تُسجل Pass دون مخرج فعلي.

## الأدلة

| ID | المعيار | المصدر/الأمر | Commit | البيئة | النتيجة | المخرج | المالك |
| --- | --- | --- | --- | --- | --- | --- | --- |
| EVD-P1-01 | تثبيت الرأس والبيئة | Git metadata, `go version`, `psql --version` | `e15acf4f57045009e15151a0799a600b55a3eac6` | Linux/amd64, Go 1.26.3, PG client 18.6, PG server binaries 16.15/18.6 متاحة؛ حالة الخدمة موضحة في سجل التشغيل | Pass (بيانات baseline فقط) | `RUN_METADATA.md` | منسق الخطة |
| EVD-P1-02A | مجموعة المستودع عدا SLO | `go test ./... -count=1 -skip='^TestPostingLatencySLO$'` | الرأس أعلاه | PG 16.15 مؤقت وأدوات PG16.15 موحدة | Pass؛ المحاولة الأولى بقيت محفوظة كفشل tool mismatch | `full_repo_without_slo_pg16tools.log`; المحاولة الأولى `full_repo_without_slo.log` | منفذ التحقق |
| EVD-P1-02B | المستهلك الخارجي المستقل | `cd test/external_consumer && go test ./... -count=1` | الرأس أعلاه | Linux/amd64, Go 1.26.3 | Pass | `external_consumer.log` | منفذ التحقق |
| EVD-P1-02C | race | `go test -race ./internal/kernel/... ./test/concurrency/... -count=1` | الرأس أعلاه | Linux/amd64, Go 1.26.3 | Pass | `race.log` | منفذ التحقق |
| EVD-P1-02D | shuffle | `go test ./internal/kernel/... -shuffle=on -count=10` | الرأس أعلاه | Linux/amd64, Go 1.26.3 | Pass | `kernel_shuffle.log` | منفذ التحقق |
| EVD-P1-02E | architecture/API/source integrity/static analysis | scripts, `go vet ./...`, `./scripts/verify_integrity.sh` | الرأس أعلاه | Linux/amd64, Go 1.26.3 | Pass | `architecture.log`, `api_compat.log`, `source_integrity.log`, `go_vet.log` | منفذ التحقق |
| EVD-P1-03 | تعارضات وثائق النطاق والإصدار | جرد الوثائق المشار إليها داخل السجل | الرأس أعلاه | وثائق المستودع عند commit المرجعي | Pass (جرد فقط، القرارات معلقة) | `DOCUMENT_CONFLICT_REGISTER.md` | منسق الخطة |
| EVD-P1-04 | فهرسة وربط الأدلة | سجل الحقول أعلاه | الرأس أعلاه | حسب كل تشغيل | Pass (baseline P1 موثق؛ SLO مفصول لمرحلة P2) | هذا الملف و`RUN_METADATA.md` | منسق الخطة |
| EVD-P2-01 | قياس SLO المحلي | `POSTING_SLO_WORKERS=16 POSTING_SLO_OPS=1000 go test -v ./test/benchmark -run '^TestPostingLatencySLO$' -count=1` | الرأس أعلاه؛ مصدر الكود دون تعديل | Linux/amd64, Go 1.26.3, PG 16.15, i7-4610M/4 CPU, 15.5 GiB | Fail: `105.405 TPS`, P50 `126.951ms`, P95 `276.512ms`, P99 `337.669ms` | `performance_slo.log`; [`P2-01_POSTGRES_SLO_BASELINE_2026-11-29.md`](../../reports/P2-01_POSTGRES_SLO_BASELINE_2026-11-29.md) | مسؤول الأداء |
| EVD-P2-02 | CPU/heap/trace تحت الحمل | SLO بنفس الحمل مع flags pprof/trace | الرأس أعلاه؛ مصدر الكود دون تعديل | Linux/amd64, Go 1.26.3, PG 16.15 local | Pass (تم الجمع)؛ القياس نفسه متأثر بالprofiling | `posting_slo_cpu.pprof`, `posting_slo_heap.pprof`, `posting_slo.trace`, `posting_slo_cpu_top.txt` | مسؤول الأداء |
| EVD-P2-02A | Benchmark pipeline تشخيصي | `BenchmarkPostingPipeline -benchtime=100x` مع profiles | الرأس أعلاه؛ مصدر الكود دون تعديل | Linux/amd64, Go 1.26.3, PG 16.15 local | Pass (قياس توجيهي فقط) | `posting_profile_benchmark.log`, `posting_cpu.pprof`, `posting_heap.pprof`, `posting.trace` | مسؤول الأداء |
| EVD-P2-02B | خطط SQL | `EXPLAIN (ANALYZE, BUFFERS)` على schema فارغ | الرأس أعلاه؛ مصدر الكود دون تعديل | PG 16.15 محلي، بلا بيانات أعمال | Pass (خطة شكلية فقط)، لا تثبت أداء حجم البيانات | `posting_explain_empty_schema.log` | مسؤول الأداء/DB |
| EVD-P2-02C | roundtrip tracing وlock wait sampling على بيانات ممثلة | tracing لكل SQL و`pg_stat_activity`/locks/deadlocks تحت حمل | — | target environment غير محددة؛ يحتاج حملًا وبيانات ممثلين | Not Run / Not Verified | لا يوجد بعد | مسؤول الأداء/DB |
| EVD-P2-03A | مراجعة ثوابت بعد lock batching | `go test ./storage/postgres/... ./test/atomic/... ./test/acid/... ./test/contract_parity/... -count=1` | مصدر الأساس `e15acf4f57045009e15151a0799a600b55a3eac6` + بصمة `p2_03_source_checksum.txt` | Linux/amd64, Go 1.26.3, PostgreSQL 16.15 local | Pass | `p2_03_regression.log` | مسؤول الأداء |
| EVD-P2-03B | قياس SLO بعد lock batching | `POSTING_SLO_WORKERS=16 POSTING_SLO_OPS=1000 go test -v ./test/benchmark -run '^TestPostingLatencySLO$' -count=1` | المصدر أعلاه مع تغيير P2-03 | البيئة المحلية نفسها | Fail: `143.192 TPS`, P50 `103.486ms`, P95 `163.698ms`, P99 `276.065ms`; تحسن ملموس مقابل P2-01 لكن لم يحقق الحدود | `performance_slo_after_lock_batch.log`, `performance_samples_after_lock_batch.json` | مسؤول الأداء |
| EVD-P3-02A | Multi-Ledger migration up/down integrity | `TestMultiLedgerMigrationRollbackSafety` | الرأس `e15acf4f57045009e15151a0799a600b55a3eac6` + بصمة source tree أدناه | Linux/amd64, Go 1.26.3, disposable PG 16.15 | Pass: row counts محفوظة؛ down يرفض secondary-ledger data | `full_repo_multiledger_2026-11-30_final.log`; `source_checksums_multiledger_2026-11-30.txt` | منفذ التحقق |
| EVD-P3-02B | Multi-Ledger PostgreSQL acceptance | `TestMultiLedgerPostgresIsolation` و`TestPhase8PostgresRLSRuntimeIsolation` | الرأس أعلاه + بصمة source tree | disposable PG 16.15; matching PG16 tools | Pass: posting/reversal/reports/balances/isolation/idempotency/audit/atomic failure/RLS | `full_repo_multiledger_2026-11-30_final.log` | منفذ التحقق |
| EVD-P3-02C | Memory parity | `TestMultiLedgerIsolation` ومجموعة contract parity | الرأس أعلاه + بصمة source tree | Linux/amd64, Go 1.26.3 | Pass | `full_repo_multiledger_2026-11-30_final.log` | منفذ التحقق |
| EVD-P3-02D | Full repository regression after Multi-Ledger | `PATH=/usr/lib/postgresql/16/bin:$PATH POSTGRES_URL=<disposable PG16> go test -p 1 ./... -count=1 -skip='^TestPostingLatencySLO$'` | الرأس أعلاه + بصمة source tree | Go 1.26.3, PostgreSQL 16.15 | Pass. Parallel-package attempt separately failed from concurrent extension DDL/schema cleanup; serialized rerun passed. | `full_repo_multiledger_2026-11-30_final.log`, `full_repo_multiledger_2026-11-30_parallel_fail.log` | منفذ التحقق |
| EVD-P3-02E | Race regression | `go test -race ./storage/memory ./storage/postgres ./test/concurrency -count=1` | الرأس أعلاه + بصمة source tree | Go 1.26.3, PostgreSQL 16.15 | Pass | `race_multiledger_2026-11-30.log` | منفذ التحقق |
| EVD-P1-02F | Compatibility/static/final consumer checks | `check_api_compat.sh`, `verify_architecture.sh`, `verify_integrity.sh`, `go vet ./...`, external consumer tests | الرأس أعلاه + بصمة source tree | Go 1.26.3 | Pass; API snapshot was corrected to exclude non-exported struct fields | `api_compat_multiledger_2026-11-30.log`, `architecture_multiledger_2026-11-30.log`, `integrity_multiledger_2026-11-30.log`, `vet_multiledger_2026-11-30.log`, `external_multiledger_2026-11-30.log` | منفذ التحقق |
| EVD-P2-03C | Current-source SLO after Multi-Ledger | `POSTING_SLO_WORKERS=16 POSTING_SLO_OPS=1000 go test -v ./test/benchmark -run '^TestPostingLatencySLO$' -count=1` | الرأس أعلاه + بصمة source tree | Linux/amd64, Go 1.26.3, disposable PostgreSQL 16.15, 4 CPU | Fail: `84.916 TPS`, P50 `182.145ms`, P95 `226.140ms`, P99 `259.292ms`; SLO remains open | `performance_slo_multiledger_2026-11-30.log` | مسؤول الأداء |
| EVD-P7-01 | Worktree release readiness report | Evidence register, test logs and explicit user governance inputs | base HEAD above + source manifest | Linux/amd64 local; production target unset | NO-GO for release readiness; this is an evidence state, not formal product-owner approval | [`RELEASE_READINESS_REMEDIATION_2026-11-30.md`](../../reports/RELEASE_READINESS_REMEDIATION_2026-11-30.md) | مالك المنتج يعيّن؛ المنفذ لا يعتمد |

### بصمة شجرة المصدر الحالية

- `git HEAD`: `e15acf4f57045009e15151a0799a600b55a3eac6`؛ تعديلات الإصلاح غير committed.
- Manifest of Go and migration SQL checksums: `source_checksums_multiledger_2026-11-30.txt` (SHA-256 `a01c0e1bb631b5d5196074f275c1ca642a10b93b9b62fe2ed6ebc69b95428013`).
- Test results are tied to this manifest, not to the clean HEAD commit alone.

## سياسة التسمية والاحتفاظ

المخرجات الجديدة محفوظة تحت `docs/evidence/2026-11-29-remediation/` بأسماء ثابتة تصف مجموعة التحقق. يسجل كل تشغيل لاحق commit ووقت التشغيل وإصدارات البيئة. لا تُستبدل الأدلة التاريخية؛ تحفظ محاولات الفشل بجانب الإعادات المصححة. السجلات الفارغة لا تعد دليل نجاح.
