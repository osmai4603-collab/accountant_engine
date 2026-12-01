# دليل توثيق محرك المحاسبة (`docs/`)

هذا الفهرس **تنظيمي للتنقل** بين وثائق مشروع `accounting_engine`، وليس مصدر حقيقة موحداً. عند التعارض تُرجَّع السلطة المرجعية الموضّحة داخل كل مجال (انظر `quality/DOCUMENTATION_ARCHITECTURE_SPECIFICATION.md`)، وتُسجَّل التعارضات في [`DOCS_CONFLICT_ANALYSIS.md`](./analysis/DOCS_CONFLICT_ANALYSIS.md).

تستخدم روابط الملفات في Markdown مسارات نسبية بفواصل `/`، ويكون النص الظاهر اسم الملف فقط. تجنّب المسارات المطلقة أو المسارات الخاصة بجهاز أو نظام تشغيل بعينه.

## هيكل المجلدات ومصادر الحقيقة

| المجلد | الغرض ومصدر الحقيقة |
| --- | --- |
| [`kernel/`](./specifications/kernel/) | المواصفات المعيارية لمجالات النواة التسعة (`v1.2.0` و`MONEY v2.6.1`) المصاغة وفق `NSM-001`. |
| [`contracts/`](./contracts/) | العقود التشغيلية والتقنية للنواة (الترحيل، الذرية، القفل، منع التكرار، التدقيق، الدقة المالية). |
| [`architecture/`](./architecture/) | المعمارية المستهدفة للنواة، خريطة الحزم، هيكل المشروع، ودليل `pkg/sdk`، و[سجل القرارات المعمارية (`P1`–`P11`)](./architecture/KERNEL_ARCHITECTURE_DECISION_RECORDS.md). |
| [`rules/`](./rules/) | قواعد العمل المحاسبية والهندسية، حصر القدرات، ومعايير القبول والنجاح. |
| [`quality/`](./quality/) | حزمة معيار جودة النواة المحاسبية `v2.0.0` وبوابات الجودة وأدلة التقييم. |
| [`plans/`](./plans/) | أرشيف تاريخي للخطط التنفيذية (5 ملفات). ليس مصدر حقيقة نشطاً؛ خط الأساس والتقارير الحالية في [`reports/`](./reports/) و[`analysis/`](./analysis/). |
| [`analysis/`](./analysis/) | تحليل التضاربات والفجوات التوثيقية؛ [التقرير الحالي](./analysis/DOCS_CONFLICT_ANALYSIS.md) (وثيقة تحليلية وليست قرار اعتماد). |
| [`reports/`](./reports/) | تقارير التحقق النهائي، [قرار الاعتماد النهائي (`GO` — `v2.0.0`)](./reports/KERNEL_RELEASE_DECISION_FINAL.md)، التكافؤ، العزل، وحقن الأعطال. |
| [`operations/`](./operations/) | [مواصفة بيئة الهدف الإنتاجية](./operations/PRODUCTION_TARGET_SPECIFICATION.md) وسجلات التشغيل و[أدلة التشغيل والتعافي والتراجع](./operations/runbooks/). |
| [`references/`](./references/) | المرجعية المنهجية لصياغة المواصفات (`NORMATIVE_SPECIFICATION_METHODOLOGY.md`). |
| [`v1.snapshot`](./api/v1.snapshot) | لقطة السطح العام للواجهة المستخدمة في فحص توافق الـ API. |
