# ARD — P1-02 مجموعة الاختبارات الأساسية

- الحالة: منفذة
- التاريخ: 2026-11-29
- Commit: `e15acf4f57045009e15151a0799a600b55a3eac6`
- PostgreSQL: server/client tools `16.15` في تشغيل المجموعة النهائية

## النتائج

| المجموعة | النتيجة | الدليل |
|---|---|---|
| المستودع الكامل عدا `TestPostingLatencySLO` | Pass | [`full_repo_without_slo_pg16tools.log`](../evidence/2026-11-29-remediation/full_repo_without_slo_pg16tools.log) |
| المستهلك الخارجي من وحدته المستقلة | Pass | [`external_consumer.log`](../evidence/2026-11-29-remediation/external_consumer.log) |
| race للنواة والتزامن | Pass | [`race.log`](../evidence/2026-11-29-remediation/race.log) |
| shuffle للنواة ×10 | Pass | [`kernel_shuffle.log`](../evidence/2026-11-29-remediation/kernel_shuffle.log) |
| architecture / API compatibility | Pass | [`architecture.log`](../evidence/2026-11-29-remediation/architecture.log), [`api_compat.log`](../evidence/2026-11-29-remediation/api_compat.log) |
| static analysis / source integrity | Pass | [`go_vet.log`](../evidence/2026-11-29-remediation/go_vet.log), [`source_integrity.log`](../evidence/2026-11-29-remediation/source_integrity.log) |
| SLO | Not Run in P1 | مستقل ومطلوب في P2؛ لا يُستنتج من استثناء SLO في full suite |

## معالجة إخفاق المحاولة الأولى

فشل التشغيل الأول لأن PATH اختار `pg_restore 18.6` مقابل خادم `16.15` (`transaction_timeout` غير معروف). حفظ السجل كما هو. أعيد التشغيل على قاعدة نظيفة وبأدوات PG16 المطابقة؛ اجتازت مجموعة المستودع كاملة، بما فيها DR وcontract parity.

لا تمثل نتيجة baseline اعتماد SLO أو إصدار المنتج.
