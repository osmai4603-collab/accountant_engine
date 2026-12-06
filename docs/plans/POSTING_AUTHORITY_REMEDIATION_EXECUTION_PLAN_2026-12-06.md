---
title: "الخطة التنفيذية لتوحيد سلطة الترحيل والمرفقات"
document_code: "AE-PLAN-POSTING-AUTHORITY-001"
version: "1.1.0"
date: "2026-12-06"
status: "مكتملة R0–R4 ضمن نطاق المستودع"
project: "accountant_engine"
language: "ar"
technical_terms: "en"
baseline: "مساحة العمل الحالية بتاريخ 2026-12-06؛ Go 1.26.3 حسب go.mod"
---

## الخطة التنفيذية لتوحيد سلطة الترحيل والمرفقات

## 1. الهدف والقرار المطلوب

إيقاف الترحيل الإنتاجي عبر `postingcompat.Engine` تدريجياً، وجعل كل قيد مرحّل يمر بتحقق `internal/kernel/posting.PostingPipeline`، مع ضمان أن حفظ القيد ومرفقات الدفتر الفرعي المطلوبة يلتزمان أو يتراجعان معاً في معاملة التخزين الفعلية.

هذه خطة تنفيذ لمسار P0 المثبت، وليست موافقة على دمج معالجي الأحداث أو إعادة تصميم وحدات IFRS. التسلسل زمني بالبوابات، لا بتقديرات أيام؛ لا تنتقل مرحلة قبل اجتياز بوابة قبولها.

**القرار المنفذ:** اعتُمدت capability اختيارية typed على Adapter بموجب [ADR مرفقات الترحيل](../architecture/ADR_POSTING_ATTACHMENTS_001.md). نُفذت مراحل R0–R3؛ تُسجّل نتيجة R4 بعد إتمام الفحوص النهائية.

## 2. الحالة الحالية والحدود

- `PostingPipeline` يتحقق من القيد ثم يفوض الكتابة إلى المضيف.
- عقد `storage.PostingWriter` يصف `CommitPosting` كعملية ذرية تشمل القيد والتسلسل والأثر المالي والتدقيق وIdempotency.
- `storage.UnitOfWorkRunner` يتيح معاملة مشتركة. لكن `UnitOfWork` الحالي لا يعرض كتابة مرفقات Subledger.
- كان `postingcompat.Engine.PostEntryWithAttachmentContext` ينفذ المرفقات ثم يحفظ القيد خارج transaction handle موحد. نُقلت مسارات الكتابة الداخلية في R2/R3 ويحظر حارس R3 رجوعها.
- مواقع التنفيذ التي نُقلت: OpenLine AR/AP، write-off، fixed assets (depreciation/disposal/impairment/CWIP)، وإعادة التقييم. تبقى واجهات التحضير/التأكيد للعمليات غير الذرية منفصلة عن مسارات `Atomic`.
- أنواع `postingcompat` مستخدمة أيضاً كعقود بيانات في Subledgers وReporting؛ لا يعني إيقاف Engine حذف الحزمة أو نماذجها.
- يظل مضيف التطبيق مسؤولاً عن ربط مستودع Subledger للقراءة بصفوف `subledger_open_lines` و`fixed_assets` التي يحدّثها الـ Adapter ذرياً.

المراجع: [تحليل صلاحية خطة المعالجة](../analysis/ACCOUNTANT_ENGINE_ARCH_REMEDIATION_PLAN_VALIDATION_2026-12-06.md)، [عقد التخزين](../../pkg/spi/storage/ports.go)، [PostingPipeline](../../internal/kernel/posting/pipeline.go)، [محرك التوافق](../../internal/orbitals/postingcompat/engine.go).

## 3. المبادئ والقيود

1. لا يُعلن القيد Posted إلا بعد نجاح Kernel Pipeline وكل الكتابات المطلوبة ضمن معاملة واحدة.
2. لا يُعاد تنفيذ قواعد Kernel داخل Subledgers أو Storage Adapter.
3. لا يُستخدم `context.Context` أو `AtomicTransaction` في حد ذاته كدليل على الذرية.
4. لا تُجرى كتابتان فعليتان بالتوازي للمسار نفسه أثناء الانتقال.
5. لا تُكسر واجهات `pkg/api/v1` أو `pkg/spi` من دون ADR واختبار توافق.
6. لا تُحذف نماذج التوافق التي ما زالت مطلوبة للقراءة أو Reporting.
7. تثبت الذرية على PostgreSQL؛ Memory وmocks مناسبان لاختبارات الوحدات فقط.

## 4. مراحل التنفيذ وبواباتها

### R0 — تثبيت baseline وجرد مسارات الكتابة

**المالك المقترح:** مسؤول Kernel + مسؤول Storage.  
**المخرج:** تقرير baseline وجرد `POSTING_PATHS_INVENTORY.md` أو تحديث وثيقة مناسبة قائمة.

المهام:

1. سجّل commit الحالي، نسخة Go الفعلية، إعداد PostgreSQL الاختباري، ونتيجة كل أمر قبل التعديل.
2. شغّل الفحوص الأساسية:

   ```bash
   go test ./... -count=1
   ./scripts/verify_architecture.sh
   ./scripts/verify_integrity.sh
   ./scripts/verify_kernel_baseline.sh
   ./scripts/check_api_compat.sh
   ```

3. احصر كل استدعاء إنتاجي لـ`PostEntryWithAttachmentContext` و`PostEntryWithOpenLineContext` وكل تغيير مباشر إلى حالة Posted.
4. صنّف استعمالات `postingcompat` إلى تنفيذ كتابة، قراءة، DTO/تحويل، واختبار.
5. لكل مسار كتابة سجّل: المستدعي، نوع المرفق، التحقق، الشركة/الدفتر، Idempotency، Audit، مخزن القيد، مخزن المرفق، حد المعاملة والاختبارات.
6. تتبّع تنفيذ `PostingPipeline` الحالي حتى `CommitPosting`، وحدد هل المرفق يمكنه الانضمام إلى المعاملة المفتوحة دون فتح معاملة متداخلة.

**بوابة R0:** baseline موثق؛ كل مستهلك تنفيذي مصنف؛ لا تُنسب إخفاقات baseline للتغيير؛ عُرفت محولات التخزين التي يجب أن تدعم المعاملة.

### R1 — حسم عقد الترحيل الذري للمرفقات — مكتمل

**المالك المقترح:** مسؤول Storage + مسؤول Kernel + مالك Subledger.  
**المخرج:** [ADR-AE-POSTING-ATTACHMENTS-001](../architecture/ADR_POSTING_ATTACHMENTS_001.md) معتمد ومطبق؛ يحدد العقد وحدود الملكية.

المهام:

1. حصر أنواع `LedgerAttachment` الفعلية، والبيانات التي تحتاج كتابتها، وما إذا كانت كل كتابة قابلة للتحويل إلى أمر/DTO typed بدلاً من callback عام.
2. تتبع مسار Post الحالي لتحديد سياق المعاملة عند استدعاء executor، مع احترام قيد عدم دعم nested Unit of Work.
3. قارن الخيارات التالية على أساس الذرية، توافق API، دعم Memory/PostgreSQL، سهولة الاختبار، وعدم تسريب SQL:
   - توسيع عقد تخزين posting بإضافة قدرة typed للمرفقات إلى وحدة العمل/commit.
   - تعريف capability داخلية اختيارية لمحول التخزين مع نقطة تركيب واحدة في Application/SDK.
   - بديل آخر يثبت أنه يشارك معاملة PostgreSQL ذاتها ولا يفتح معاملة جانبية.
4. حدّد ماذا يحدث عند فشل القيد، المرفق، Audit، Idempotency، أو Commit، بما في ذلك unknown outcome بعد نجاح commit وانقطاع الاستجابة.
5. وثّق أثر القرار على `pkg/spi` و`storage/memory` و`storage/postgres` قبل كتابة مسار الإنتاج.

**بوابة R1:** لا يبدأ النقل الإنتاجي قبل إثبات أن التصميم ينفذ الكتابات ضمن transaction handle نفسه، ووجود خطة اختبار rollback حقيقية على PostgreSQL.

### R2 — تنفيذ المسار الذري ونقل أول مستهلك — مكتمل

**المخرج:** `AtomicPostingMutationWriter` في SPI وMemory/PostgreSQL، ونقل write-off مع rollback فعلي على PostgreSQL وإعادة replay بعد unknown outcome.

المهام:

1. أضف capability/العقد المتفق عليه في R1، مع تنفيذ محول Memory واختبارات وحدات.
2. أضف تنفيذ PostgreSQL يكتب القيد والمرفق المطلوبين داخل transaction scope واحد؛ لا تنفذ attachment قبل فتح المعاملة أو بعد commit.
3. اربط executor بـ`PostingPipeline` بحيث لا يستطيع Subledger تعيين Posted بنفسه.
4. انقل مسار write-off فقط أولاً؛ حافظ على Payload والـ IDs وActor وReason ومفاتيح Idempotency والسلوك التجاري الحالي.
5. أضف اختبار فشل حقن للمرفق بعد بدء معاملة PostgreSQL، ثم تحقق أن القيد والمرفق وسجل Idempotency لم يلتزم أي منها.
6. أضف اختبار unknown outcome بعد commit وإعادة الطلب بالمفتاح نفسه، للتحقق من استرجاع النتيجة من دون كتابة مكررة.

**بوابة R2:** write-off يمر عبر Kernel؛ الاختبارات المحاسبية والتعاقدية الحالية تمر؛ PostgreSQL يثبت rollback والتكرار؛ لا يوجد dual-write.

### R3 — نقل بقية مستهلكي الترحيل — مكتمل

**المخرج:** نُقلت مسارات AR/AP والأصول وإعادة التقييم إلى Kernel Pipeline وmutations typed؛ احتُفظ بعقود `postingcompat` اللازمة للقراءة والتوافق.

المهام:

1. انقل مسارات `fixed_assets.go` بعد حصر العمليات التي تستعمله (بما فيها الاستهلاك/التصرف إن ظهرت في R0).
2. انقل `asset_revaluation.go` مع اختبار المحافظة على تاريخ التقييم والعملة والتقريب والـ reference.
3. لكل مسار، أضف اختباراً يثبت رفض قيد غير متوازن/حساب أو فترة غير مؤهلة قبل الحفظ.
4. تحقق من تساوي نتائج المسار السابق والجديد على fixtures محاسبية ثابتة، من دون تشغيل المسارين للكتابة على بيانات واحدة.
5. أزل اعتماد التنفيذ على `postingcompat.Engine` من ملفات الإنتاج فقط بعد اجتياز كل عملية بوابتها؛ أبقِ الأنواع والمحولات الضرورية حتى قرار مستقل.

**بوابة R3:** لا توجد استدعاءات إنتاجية لمحرك `postingcompat`؛ كل المرفقات الكتابية تمر عبر عقد التخزين الذري؛ نتائج التحقق والسلوك المحاسبي موثقة ومقارنة.

### R4 — تقوية الحواجز والإغلاق — مكتمل

**المخرج:** قواعد تمنع عودة مسار الترحيل الموازي وسجل تنفيذ محدث.

**المنجز:** أضيفت قاعدتا `R3f` و`R3g` إلى Architecture Guard مع fixtures، وأضيف اختبار عقد مشترك يمر على Memory وPostgreSQL ويثبت rollback وإعادة replay. أصلح `check_api_compat.sh` ليستخدم اسم module من `go.mod` ويطبع التخطيط الداخلي غير المصدّر من المقارنة؛ لم يُحدّث snapshot.

**نتائج التنفيذ النهائية (Go 1.26.3، HEAD `59b2a0679528032674b3857cb0ff53ba86ab453b`):**

| الفحص | النتيجة |
|---|---|
| `go test ./... -count=1` | PASS؛ شمل `storage/postgres` و`test/contract_parity`. |
| اختبار mutation المشترك | PASS على Memory وPostgreSQL؛ rollback قبل Audit وreplay بعد unknown outcome. |
| `go test -race` لـ`subledgers`, `pkg/sdk`, `storage/memory`, `storage/postgres`, `test/contract_parity` | PASS؛ ويغطي اختبار العقد المشترك التزامن على المفتاح نفسه. |
| `scripts/verify_architecture.sh` | PASS بجميع القواعد، بما فيها R3f/R3g. |
| `scripts/check_api_compat.sh` | PASS؛ لم يُحدّث `docs/api/v1.snapshot`. |
| `scripts/verify_integrity.sh` | PASS بعد إضافة `doc.go` إلى حزمتَي تخزين PostgreSQL لـIFRS 15 و16. |
| `git diff --check` وبحث استدعاءات Engine الإنتاجية | PASS؛ لا فروق whitespace ولا استدعاءات Engine في `internal/` أو `pkg/` خارج حزمة التوافق. |

أضيف `doc.go` إلى حزمتي PostgreSQL لـIFRS 15/16 لإزالة إخفاق integrity baseline. وُسمت واجهة `ECLPostingApplication` legacy في IFRS 9 بأنها deprecated، وتوثقت مسارات التطبيق وStandardPosting التي تمر عبر Kernel. لا يوجد تنفيذ لمحول المضيف legacy في هذا المستودع، وهو حد تكامل خارجي مستثنى من نطاق R2/R3؛ تبقى على المضيف مسؤولية استخدام المسار القياسي. لم تتغير API snapshot أو ملفات المستخدم غير المرتبطة.

المهام:

1. أضف قاعدة Architecture Guard تمنع استدعاء محرك التوافق في ملفات الإنتاج، مع fixture إيجابي وسلبي.
2. أضف contract tests مشتركة لمحول Memory وPostgreSQL على atomic posting + attachment + idempotency.
3. حدّث خريطة Kernel وADR وسجل المخاطر بما يصف العقد المنفذ بدقة.
4. شغّل مجموعة التحقق الكاملة على Go 1.26.3، ثم اختبارات PostgreSQL وrace ذات الصلة، وسجّل النتائج والبيئة.
5. راجع API snapshot ونتيجة `check_api_compat.sh`؛ لا تحدّث snapshot لتجاوز فشل توافق غير مفسر.

**بوابة R4:** اجتازت الفحوص المسجلة وشروط DoD ضمن نطاق المستودع. حد IFRS 9 الخارجي موثق وموجّه إلى مسار Kernel القياسي.

## 5. اختبارات القبول المطلوبة

### Kernel وApplication

- قيد غير متوازن، فترة مغلقة، حساب غير مؤهل، عملة غير مسموحة، أو شركة غير مطابقة لا تصل إلى executor ولا تكتب أثراً.
- فشل ValidateAttachment لا يحفظ القيد.
- فشل كتابة المرفق بعد بدء transaction يلغي القيد والتسلسل وسجل Idempotency/Audit الذي ينتمي للعملية.
- فشل حفظ القيد أو Audit المطلوب يلغي المرفق.
- المفتاح نفسه والحمولة نفسها يعيدان النتيجة نفسها؛ المفتاح نفسه بحمولة مختلفة ينتج conflict واضح.
- طلبان متزامنان للقيد/المفتاح نفسيهما لا ينتجان مرفقاً أو قيداً مكرراً.
- بيانات شركة لا يمكن أن تقرأ أو تكتب في نطاق شركة أخرى.

### PostgreSQL

- اختبارات integration تستخدم PostgreSQL حقيقياً وإعداد CI المعتمد، لا mocks.
- تحقق مباشر بعد كل fault point من حالة Journal Entry وSubledger Attachment وAudit وIdempotency.
- اختبر rollback عند فشل attachment، فشل posting writer، وفشل commit.
- اختبر فقد الاستجابة بعد commit وإعادة الطلب، بما يطابق ضمان unknown-outcome الحالي.
- شغّل `go test -race` للحزم المتأثرة واختباراً متعدد العمليات/الاتصالات حيث يدعم harness ذلك.

## 6. أعمال لاحقة مستقلة عن P0

لا تدمج هذه الأعمال في تغييرات R2/R3:

1. **EventBridge:** تغيير مستقل لتقليص `b.mu` حول I/O، بعد تثبيت claim/uniqueness الدائم واختبارات multi-process. لا تدمجه مع SDK Event Ingestion إلا بقرار سلوكي لاحق.
2. **Year-End audit:** حسم هل فشل `AppendAudit` يجب أن يفشل الإقفال/إعادة الفتح، ثم إصلاح السلوك واختباره في PR منفصل.
3. **Builder Observer:** استبدال type assertion بحقن constructor/option في تغيير محدود.
4. **IFRS 15/16:** لا تبدأ Outbox/Saga قبل توثيق use case فعلي يكتب aggregate وقيداً عبر حد تخزين.
5. **Public API aliases:** مراجعة مستقلة وفق أثر توافق مثبت؛ لا تدخل في مسار P0.

## 7. Definition of Done

- [x] لا توجد استدعاءات إنتاجية لترحيل القيد عبر `postingcompat.Engine`.
- [x] مسارات الترحيل الداخلية التي يملكها المستودع تمر عبر Kernel Posting Pipeline. حد IFRS 9 legacy الخارجي موثق في [ADR](../architecture/ADR_POSTING_ATTACHMENTS_001.md#حد-واجهة-المضيف-في-ifrs-9)، والدالة مهملة؛ مسارا التطبيق وStandardPosting القياسيان يستخدمان خدمة التطبيق.
- [x] القيد والمرفقات المطلوبة وIdempotency/Audit اللازمة تلتزم ذرياً على PostgreSQL.
- [x] اختبارات الفشل تثبت rollback من حالة قاعدة البيانات، لا من mock فقط.
- [x] إعادة المحاولة والتزامن لا ينتجان كتابة مكررة، مع حفظ عزل الشركات.
- [x] لم تُحذف نماذج التوافق التي ما زالت مطلوبة للقراءة/Reporting.
- [x] Architecture Guard وAPI compatibility والاختبارات المطلوبة ناجحة على Go 1.26.3.
- [x] ADR وخريطة المعمارية وسجل baseline محدثة بالنتائج الفعلية.

## 8. التراجع وإدارة التغيير

- قسّم التنفيذ إلى تغييرات صغيرة: العقد، محول التخزين، write-off، fixed assets، revaluation، ثم الحواجز.
- لا تشغّل الكاتب القديم والجديد للحدث نفسه. يكون التحويل عبر نقطة composition واحدة، ويكون الرجوع بإعادة توجيه ذلك المسار إلى التنفيذ السابق قبل تفعيل النشر الكامل.
- احتفظ بالتنفيذ القديم حتى اجتياز بوابة كل مستهلك؛ لا تحذف أنواع البيانات أو مخازن القراءة ضمن PR النقل.
- عند إخفاق اختبار PostgreSQL، أوقف الانتقال عند المستهلك الحالي، أصلح سبب الذرية/التوافق، وأعد الاختبارات نفسها قبل نقل مستهلك آخر.

## 9. المراجع

- [تحليل التحقق من الخطة الأصلية](../analysis/ACCOUNTANT_ENGINE_ARCH_REMEDIATION_PLAN_VALIDATION_2026-12-06.md)
- [Kernel Posting Pipeline](../../internal/kernel/posting/pipeline.go)
- [PostingCommit وPostingWriter](../../pkg/spi/storage/ports.go)
- [عقد Unit of Work](../../pkg/spi/storage/transaction.go)
- [ترحيل PostgreSQL](../../storage/postgres/posting.go)
- [محرك postingcompat](../../internal/orbitals/postingcompat/engine.go)
- [مسار write-off](../../internal/orbitals/subledgers/writeoff.go)
- [مسارات الأصول](../../internal/orbitals/subledgers/fixed_assets.go)
- [إعادة تقييم الأصول](../../internal/orbitals/subledgers/asset_revaluation.go)

**نقطة البدء التنفيذية:** R0 فقط. لا يبدأ تعديل سلوك الإنتاج حتى تُوثق نتائج baseline ويُعتمد قرار R1 حول عقد المرفقات الذري.
