# جرد إثبات Multi-Ledger بعد قرار إدخاله في النطاق

> **ملحق 2026-11-30:** جرد هذا الملف يحفظ حالة ما قبل التنفيذ. اكتمل الآن تنفيذ وإثبات repository-level لـPostgreSQL وMemory؛ راجع [ARD-P3-02](../ard/ARD-P3-02-multiledger-postgres.md) وخطة [ترحيل PostgreSQL](../plans/MULTI_LEDGER_POSTGRES_MIGRATION_PLAN.md). ما زالت ترقية الإنتاج، grants، workload الإنتاجي، والمراجعة/الموافقة النهائية غير محسومة.

- تاريخ الجرد: `2026-11-29`
- مصدر كود المراجعة: `e15acf4f57045009e15151a0799a600b55a3eac6`
- قرار النطاق: المستخدم قرر أن Multi-Ledger داخل المنتج ويجب إثباته.
- الحالة: `In Scope / Not Verified / Not Supported across adapters`؛ لا تعتمد حالة Complete.

## ما يثبته التنفيذ الحالي

| جزء العقد | Memory | PostgreSQL | الملاحظة |
| --- | --- | --- | --- |
| Context API | `storage.WithLedgerContext` و`LedgerFromContext` موجودان | لا يوجد استهلاك لـ`LedgerFromContext` في Driver | SPI helper وحده لا يثبت عزل محول |
| كتابة/قراءة القيود | Memory يربط EntryID بـLedgerID في map داخل Driver ويخفي الإدخالات الأخرى | مخطط `account_moves` ومعاملات Driver الحالية scoped بـ`CompanyID` فقط | Memory اختبار جزئي؛ PostgreSQL غير مثبت |
| الأرصدة | Memory يحسب الرصيد من القيود المرئية في الدفتر | `account_balances` وفهارس/queries لا تحمل LedgerID | لا يثبت parity |
| Idempotency | Memory يسبق المفتاح بـ`ledger:<id>:` للدفتر غير الافتراضي | Postgres يستخدم company/scope؛ لا يدخل LedgerID من context | إعادة المفتاح في دفترين ليست مثبتة للمحول |
| Audit | سجل memory hash chain و`governanceAuditLogs` مفهرسان بالشركة فقط ولا يستخدمان Ledger context | سلسلة audit مقفلة ومتسلسلة بـCompanyID فقط | لا يثبت فصل سجل التدقيق حسب ADR P12-01 |
| Closing/reporting | بعض مسارات Memory تفلتر entries المرئية | لم يُثبت عزل كل reporting/closing paths | قبول المنتج ناقص |
| اختبار | `storage/memory/multi_ledger_test.go::TestMultiLedgerIsolation` | لا يوجد اختبار PostgreSQL مماثل | الاختبار الحالي لا يثبت المنتج كاملًا |

## الدليل ومخاطر التصنيف

- [ADR P12-01](../architecture/KERNEL_ARCHITECTURE_DECISION_RECORDS.md#adr-p12-01) يطلب عزل القيود والأرصدة وIdempotency والتدقيق والتقارير، مع الحفاظ على الدفتر `primary` افتراضيًا.
- [مصفوفة التتبع](../quality/UNIFIED_CAPABILITY_TRACEABILITY_MATRIX.md) تصف القدرة Complete استنادًا إلى محول Memory فقط؛ هذا لا يستوفي عقد ADR ولا قرار المستخدم الحالي.
- [Scope Profile](../quality/SCOPE_PROFILE_KERNEL_v1.md) كان يصنف القدرة خارج النطاق؛ ذلك التصنيف superseded لقرار النطاق الذي اتخذه المستخدم في 2026-11-29، لكنه لم يُحدّث هنا إلى Supported لأن الأدلة ناقصة.

## الخلاصة والإجراء

نطاق المنتج صار يشمل القدرة، لكن الأدلة الحالية لا تثبت دعمها كقدرة منتج. يثبت الاختبار الحالي جزءًا من العزل في محول Memory فقط. PostgreSQL ومفاتيح idempotency والتدقيق والتقارير تحتاج تنفيذًا واختبارات parity. يتطلب تحقيق ذلك تعديل مخطط PostgreSQL وسلوك التخزين/القراءة؛ يحتفظ هذا الجرد بالنتيجة `Not Verified` ولا يغيّر schema أو العقود العامة.
