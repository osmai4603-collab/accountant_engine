# سجل تعارضات الوثائق والقرارات

- Run ID: `RUN-20261129-REMEDIATION-P1`
- Commit المراجع: `e15acf4f57045009e15151a0799a600b55a3eac6`
- تاريخ الجرد: `2026-11-29`
- النطاق: `docs/quality/`, `docs/reports/`, `docs/evidence/`, `internal/kernel/KERNEL_RELEASE_BASELINE.md`

هذا سجل جرد، ولا يغير أي قرار تاريخي أو نطاق منتج. الأدلة القديمة تبقى مرتبطة برؤوسها المسجلة.

| ID | الموضوع | المصدر/الموضع | الحالة والتعارض | مصدر الحقيقة المقترح | القرار المطلوب |
| --- | --- | --- | --- | --- | --- |
| CON-001 | SLO مقابل بيئة القياس | `docs/quality/PROJECT_WIDE_QUALITY_ASSESSMENT_2026-11-28.md` §النتيجة والخلاصة؛ `docs/reports/PERFORMANCE_REMEDIATION_v2.2_2026-11-29.md` §3-4؛ `docs/quality/SCOPE_PROFILE_KERNEL_v1.md` §2 | الحدود المنشورة `1000 TPS / P50≤15ms / P95≤50ms`، والقياسات المحلية فشلتها؛ تقرير R5 أحدث يسجل تحسنًا لكنه يؤكد أن الحدود لم تتحقق. نتائج 11/28 لا تثبت الرأس الحالي. | سجل SLO معتمد + RUN_METADATA وقياس مرتبطان بالـ commit؛ لا يعتمد التقرير الأقدم على الجديد | لا تغيير للحدود دون موافقة صريحة؛ يلزم هدف بيئة وقرار أداء جديد |
| CON-002 | Multi-Ledger | `docs/quality/UNIFIED_CAPABILITY_TRACEABILITY_MATRIX.md` (صف Complete) مقابل `docs/quality/SCOPE_PROFILE_KERNEL_v1.md` §§5,8 (Out of Scope)؛ `docs/reports/KERNEL_RELEASE_DECISION_FINAL.md` §§G08 والقيود | المصفوفة تصف اكتمالًا، بينما ملف النطاق وقرار الإصدار النهائي يستبعدان القدرة. هذه حالة متعارضة وليست دعمًا مثبتًا. | Scope Profile المعتمد للنسخة مع CHG لاحق معتمد؛ قرار الإصدار هو سجل تاريخي لرأسه | قرار مالك المنتج: داخل/خارج النطاق؛ لا نعدل الحالة أو العقود هنا |
| CON-003 | قرار الإصدار والرأس | `docs/reports/KERNEL_RELEASE_DECISION_FINAL.md`; `docs/evidence/2026-11-28-project-assessment/RUN_METADATA.md`; تقرير تقييم المشروع | GO/waiver السابق يخص commit آخر (`90c121e` أو `0e0f81a` حسب الوثيقة/الجولة)؛ ولا ينتقل إلى `e15acf4`. تقييم الرأس السابق أعلن NO-GO لأهداف الأداء. | قرار إصدار جديد وRUN_METADATA لكل commit مرشح | يلزم مراجعة مستقلة وسلطة إصدار محددة قبل GO |
| CON-004 | نطاق ادعاءات IFRS/IAS | `docs/quality/UNIFIED_CAPABILITY_TRACEABILITY_MATRIX.md`; `docs/quality/PROJECT_WIDE_QUALITY_ASSESSMENT_2026-11-28.md`; `docs/reports/KERNEL_RELEASE_SIGNOFF.md` (موسوم SUPERSEDED) | وجود وحدات واختبارات لا يثبت مطابقة معيارية؛ تقرير الجودة يشير إلى ادعاءات غير مؤيدة بمراجعة مستقلة، بينما وثائق توقيع قديمة تحتوي عبارات أوسع وهي ملغاة. | ملف مراجعة لكل معيار وإصدار مع رأي مراجع محاسبي مستقل | تحديد مالك المراجعة ومستوى الادعاء المسموح؛ تبقى المطابقة Not Verified |
| CON-005 | أدلة الاختبارات حسب الرأس | `docs/quality/COMPLIANCE_TEST_SUITE_INDEX.md` §§سجل التشغيل؛ مجلدات `docs/evidence/2026-11-28-final/` و`2026-11-28-project-assessment/` | سجلات موجودة لكنها مرتبطة بـ `90c121e` أو `0e0f81a` أو وصف `e4e671c+`؛ لا يجوز نقل Pass إلى الرأس الحالي. | سجل أدلة يحمل commit/بيئة/أمر/نتيجة لكل تشغيل | أعيد إنشاء baseline على commit الخطة؛ أي فجوة Not Verified حتىها |
| CON-006 | Multi-Ledger مقابل عزل الشركة | `docs/quality/COMPLIANCE_TEST_SUITE_INDEX.md`؛ `docs/quality/SCOPE_PROFILE_KERNEL_v1.md`; `docs/reports/multi_company_isolation_report.md` | بعض الجداول تسمي فحوص العزل العامة مع ACC-009؛ لكن التقارير تفصل CompanyID isolation عن Multi-Ledger. | مصفوفة قدرات تفصل الحدود والاختبارات لكل واحدة | لا تعتبر أدلة عزل الشركة إثباتًا لتعدد الدفاتر |

## قائمة قرارات معلقة

1. تأكيد حدود SLO كأهداف إصدار وبيئة الهدف لقياسها.
2. حسم نطاق Multi-Ledger وتحديد المحولات/واجهات الاستخدام المدعومة.
3. تسمية مراجع محاسبي مستقل وتحديد صياغة ادعاءات IFRS/IAS.
4. تحديد المراجع المستقل وسلطة GO/NO-GO.
5. تحديد Target Environment (إصدارات Go/PostgreSQL، OS/architecture، الموارد وحمل العمل).

لم تحذف أو تعدل أي وثيقة تاريخية. البند التحريري الممكن لاحقًا هو وسم صفوف المصفوفة المتعارضة بأنها Pending Approval بعد قرار مخول؛ لم يجر هذا التغيير في هذا الجرد.
