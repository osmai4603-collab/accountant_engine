# الخطة التنفيذية الشاملة لإكمال وحدات المعايير في `modules/`

| الحقل | القيمة |
| --- | --- |
| رمز الخطة | `AE-PLAN-MODULES-COMPLETE-1.0` |
| تاريخ الخطة / آخر مراجعة | 2026-11-29 / 2026-12-01 |
| الحالة | قيد التنفيذ في `accountant_engine`؛ الخطة ليست شهادة امتثال أو موافقة إصدار |
| المستودع المرجعي | `/home/osm/StudioProjects/cashflow_system/accountant_engine` |
| مستودع المقارنة خارج النطاق | `/home/osm/StudioProjects/cashflow_system/accounting_engine` |
| تحليل الفجوات الحالي | [تحليل اكتمال الوحدات المعيارية — 2026-12-01](../analysis/MODULES_COMPLETENESS_ASSESSMENT_2026-12-01.md) |
| تحليل سابق | [تحليل اكتمال الوحدات المعيارية — 2026-11-29](../analysis/MODULES_STANDARD_COMPLETENESS_ANALYSIS.md) |
| المعيار الداخلي الحاكم | [مواصفة بوابات الجودة](../quality/QUALITY_GATES_SPECIFICATION.md) |

**معايير المصدر الرسمية:**

- [IFRS 15](https://www.ifrs.org/issued-standards/list-of-standards/ifrs-15-revenue-from-contracts-with-customers/)
- [IFRS 9](https://www.ifrs.org/issued-standards/list-of-standards/ifrs-9-financial-instruments/)
- [IFRS 16](https://www.ifrs.org/issued-standards/list-of-standards/ifrs-16-leases/)
- [IAS 12](https://www.ifrs.org/issued-standards/list-of-standards/ias-12-income-taxes/)
- [IFRIC 23](https://www.ifrs.org/issued-standards/list-of-standards/ifric-23-uncertainty-over-income-tax-treatments/)

---

### سجل تقدم التنفيذ — 2026-12-01

- **P0/M0-1:** سُجّل commit وبيئة Go وPostgreSQL ونتائج الاختبارات في [`ARD خط الأساس`](../evidence/2026-12-01-modules-baseline/ARD.md). اختبارات الوحدات والاختبارات الكاملة للمشروع ناجحة.
- **P0/M0-2:** أُنشئت [خريطة أولية لمعرفات المتطلبات والفقرات](../standards/MODULES_REQUIREMENT_PARAGRAPH_MAP.md)؛ اعتماد الإصدار والتعديلات والولاية ومراجعة الفقرات ما زال مطلوباً.
- **P1:** مصفوفة المشروع صُححت لتعرض قدرات المعايير الأربع `Limited` بدلاً من `Complete`. أضيف `StandardProfileConfig.Validate()` واختباره. الأدلة في [`ARD P1`](../evidence/2026-12-01-modules-p1/ARD.md).
- **P5:** عولج خطأ يُظهر استخداماً أكبر لترحيل الخسائر الضريبية من المبلغ الذي خفّض فعلياً الربح الخاضع للضريبة؛ أضيف اختبار رجوع موثق في [`ARD P1`](../evidence/2026-12-01-modules-p1/ARD.md).
- **استئناف التنفيذ — 2026-12-01:** أضيفت حالات المتطلبات `NotStarted` و`Supported` و`Verified` و`OutOfScope` مع شروط تحقق للأدلة والمراجعة؛ وسُجل تغيير العقد العام في لقطة API. في IFRS 15 أضيفت أدلة التقييم المؤرخة للعقد والمقابل المتغير والتمويل، وسجل تاريخي معزول لتعديلات العقود، ومدخلات مضيف مؤرخة للأصيل/الوكيل وترخيص الملكية الفكرية. تبقى هذه المتطلبات `Limited`؛ لا يغلق ذلك M2-4 (العكس)، أو M2-5 (الإلغاء وإعادة تقييم الإتاوة)، أو M2-6 (مخزن إنتاجي)، ولا يستبدل vectors معتمدة أو مراجعة مستقلة. نتائج التشغيل في [`ARD استئناف التنفيذ`](../evidence/2026-12-01-modules-resume/ARD.md).
- **متابعة M2-4 — 2026-12-01:** أضيف عكس مؤرخ لآخر تعديل prospective أو cumulative catch-up إذا بقيت حالة العقد كما كانت بعد التعديل ولم يحدث ترحيل لاحق؛ عكس catch-up يعيد مسودة قيد متوازنة، والعكس الصفري لا ينشئ قيداً. يرفض عكس separate contract لأن إلغاء العقد المرتبط وترحيلاته يحتاج تنسيقاً مع المخزن والتطبيق المضيف. هذا يسد جزءاً من بند النموذج فقط، ولا يثبت عكس القيد المنشور أو idempotency في مخزن دائم. راجع [`ARD استئناف التنفيذ`](../evidence/2026-12-01-modules-resume/ARD.md).
- **متابعة M2-5 وM2-6 — 2026-12-01:** أضيف سجل حياة لترخيص IP يحفظ تقييمات الفترات وإعادة تقييمها وحركة الإيراد، ويسجل إلغاءً مؤرخاً يمنع التقييم اللاحق دون إنشاء قيد عكسي. رُبط جدول PostgreSQL الموجود بموائم `ContractStore` ذي عزل الشركة، وحذف منطقي، وإيصالات idempotency دائمة لأحداث الاعتراف؛ صار فشل الاستعادة أو الحفظ يعيد خطأ ولا يؤكد حالة محلية. لم يُتحقق بعد من تشغيل الموائم على PostgreSQL هنا، ولا من الاستعادة والأداء في بيئة إنتاج؛ عكس الترحيل وتخزين سجل حياة الترخيص يحتاج تكامل التطبيق المضيف.
- **متابعة M3-4 — 2026-12-01:** أصبح إلغاء الاعتراف IFRS 9 يتطلب قراراً مؤرخاً من المضيف ومصدره وسببه ودليله؛ يغطي النقل الكامل والجزئي وعدم الإلغاء، ويخصص الرصيد والسماحية بحسب القيم العادلة النسبية في النقل الجزئي، ويحسب أثر التعديل والشطب، ويولد مسودة قيد متوازنة بمعرف حدث ثابت. لا يقرر المحرك تحقق نقل المخاطر/السيطرة أو جوهرية التعديل، ولا يرحل القيد إلى التطبيق.
- **متابعة M3-5 — 2026-12-01:** صار تقييم hedge يطلب identifiers ونسبة وأهداف التعيين وأدلة وموافقة المضيف على العلاقة الاقتصادية وهيمنة مخاطر الائتمان ومنهج dollar-offset؛ يرفض مدخلات الارتباط غير المؤهلة واتجاه الحركة غير المعوض. يظل أحادي الفترة: لا إعادة موازنة أو إنهاء أو recycling/basis adjustment ولا تاريخ دائم أو ترحيل قيود.
- **متابعة M4-2 — 2026-12-01:** أضيف منشئ قياس ابتدائي يتطلب نوع المعدل (implicit أو IBR) ومصدره ومرجعه ومبرر اختياره وتاريخ تقييمه وفعاليته وصلاحيته عند بدء الإيجار؛ يقبل مخصص التفكيك المقاس من المضيف مع مرجع دليله ويضيفه إلى أصل حق الاستخدام. يبقى اختيار المعدل وقياس المخصص مسؤولية المضيف، ولا تغطي الإضافة بعد جدول القياس الدفعات الشهرية/المقدمة كاملة أو معالجة المخصص الضريبي والقيد المتكامل.
- **متابعة M4-3 — 2026-12-01:** أضيف `EvaluateLeaseModification` مع توثيق قرار المضيف؛ يقيس separate lease أو يعيد قياس non-separate، ويعالج تخفيض النطاق الجزئي بنسبة يوردها المضيف مع إزالة ROU/التزام حصة منهما وgain/loss وقيد متوازن. أضيف `EvaluateLeaseReassessment` ليفرض دليلاً مؤرخاً ويستخدم المعدل الأصلي لتغير المؤشر/المعدل وضمان القيمة المتبقية، ومعدلًا جديداً موثقاً لتغير الفائدة العائمة أو مدة الإيجار أو خيار الشراء، وفق 39-43؛ ويولد `BuildReassessmentEntry` قيداً متوازناً بمفتاح مستقل عن تعديل العقد. وأضيف `EvaluateLeaseTermination` لإنهاء كامل موثق مع قيد متوازن ومفتاح ترحيل يشمل مرجع الإنهاء. ما زال سجل دورة الإيجار الدائم وترحيل/عكس قيود الإنهاء والتعديل وإعادة القياس عبر التطبيق المضيف مفتوحاً.
- **متابعة M4-5 — 2026-12-01:** أضيف مدخل انتخاب موثق للإعفاء قصير الأجل على مستوى فئة الأصول وللأصل منخفض القيمة على مستوى كل إيجار، مع التاريخ والمصدر والمرجع والمبرر؛ يبقى اختبار أهلية الأصل/الفئة وصحة السياسة والحد المحلي للمضيف.
- **متابعة M4-6 — 2026-12-01:** صححت مسار البيع وإعادة الاستئجار: التزام الإيجار لا يتغير بفرق سعر الأصل؛ القيمة السوقية الحالية لتدفقات leaseback تحدد نسبة ROU المحتفظ به، وفرق البيع عن القيمة العادلة أو PV السوقي يُعرض منفصلاً كقسط مسبق أو تمويل إضافي. أضيفت مراجع مؤرخة لقرار IFRS 15 والقيمة العادلة وPV السوقي. أضيف أيضاً دليل قرار المضيف لتصنيف sublease وتخصيص نسبة ROU المشطوب. تبقى هذه أحكام مضيف، ولا يغطي المسار قيود ومحاسبة ما بعد البيع المعدلة لـ102A أو جدول حياة sublease.
- **متابعة M4-7 — 2026-12-01:** أضيف مخزن PostgreSQL لعقود المستأجر في `ifrs16_lease_contracts` مع RLS للشركة، حذف منطقي، ومنع إعادة استخدام المرجع، والتحقق بإعادة احتساب أرصدة البداية قبل الحفظ وبعد الاستعادة. المخزن لا يحفظ أنواع عقود المؤجر والإعفاء أو حالات إعادة القياس، ولا يضمن atomicity مع قيد اليومية/نسخ احتياطية إنتاجية.
- **متابعة M4-4 — 2026-12-01:** أضيف مدخل موثق لقرار المؤجر operating/finance؛ يتطلب منشئ finance lease معدل implicit مؤرخاً ومصدراً ولا يقبل IBR. تبقى مؤشرات تصنيف المخاطر والعوائد، قياس residual، سياسة depreciation، والاستعادة الفعلية للمؤجر من مسؤولية المضيف.
- **متابعة التنفيذ — 2026-12-01:** في IFRS 9 صار مصدر وتاريخ أدلة business model وSPPI وإعادة التصنيف جزءاً من عقد التصنيف وبصمة القياس/ECL، مع رفض اللقطة المصدرية المنتهية وبوابة حوكمة نموذج تتطلب تقريراً مبصوماً وموافقة ومراجعاً مستقلاً غير منتهي الصلاحية. في IFRS 16 أضيف تسجيل قرار المضيف عن وجود الإيجار وفصل المكونات وتوزيع المقابل عليها. في IAS 12 أضيفت provenance للضريبة الجارية والمقاصة والإفصاح، وحُفظت الأرصدة الضريبية غير المستخدمة. لا تغلق هذه الإضافات دورة إلغاء الاعتراف/التحوط، دورة حياة الإيجار، أو مراجعة قانون الضرائب والإفصاحات؛ جميع القدرات باقية `Limited`. الأدلة في نفس ARD.
- **النطاق المعدّل بطلب المستخدم:** التنفيذ البرمجي محصور في `accountant_engine`؛ مستودع المقارنة خارج النطاق ولا تُجرى فيه تعديلات.
- **المراجعة والإصدار:** لا توجد مراجعة مهنية مستقلة أو أدلة بيئة إنتاج؛ لن يُعلن `Complete` أو امتثال نهائي قبل إغلاق هذه الشروط.

---

### قرار التنفيذ وترتيبه بناء على تحليل 2026-12-01

خلص التحليل الحالي إلى أن الوحدات الأربع **محدودة وغير مكتملة كتطبيق كامل للمعايير**. لا تعني هذه الخطة أن كل حكم محاسبي يجب أن يتحول إلى كود؛ يجوز أن يبقى الحكم لدى المضيف عندما تكون مسؤوليته موثقة، ويثبت العقد المدخلات ومصدرها وأدلتها وتاريخ اعتمادها. أما الحسابات التي تعلن الوحدة أنها تنفذها فيلزم تتبعها واختبارها ومراجعتها.

| المرحلة | وضعها في 2026-12-01 | العمل التالي ومعيار الخروج |
| --- | --- | --- |
| P0 — خط الأساس | موثق في ARD؛ أعِد تشغيل خط أساس نظيف قبل بدء الإصدارات أو إصدار القرار النهائي | ثبت commit وبيئة التشغيل وحالة الشجرة، وسجل نتائج كل أمر ودليلها دون خلط تغييرات محلية سابقة |
| P1 — الملف والوصف | توجد تغييرات واختبارات موثقة في ARD P1؛ ملفات المعايير ما زالت تتطلب إعداد المضيف | اعتمد الإصدار والتعديلات وتاريخ النفاذ والولاية، وحّد حالات المتطلبات والأوصاف، وتأكد من أن التفعيل يرفض الملف غير المكتمل |
| P2 — IFRS 15 | جزئية؛ أضيف سجل حياة للإتاوات وعكس مشروط للتعديلات وموائم PostgreSQL وإيصالات posting دائمة؛ عكس separate contract، تكامل ترحيل التعديلات، والتحقق التشغيلي ما زالت مفتوحة؛ الحالة `Limited` | أكمل الربط المحاسبي للعكس والإلغاء، تحقق موائم PostgreSQL والاستعادة والأداء في البيئة المستهدفة، دورة الإفصاح والـgolden/failure vectors ومراجعة المرحلة للنطاق المعتمد |
| P3 — IFRS 9 | جزئية؛ أدلة التصنيف/اللقطة/الحوكمة ومخرجات derecognition محدودة ومدعومة بالأدلة؛ أضيف تحقق تعيين hedge وdollar-offset أحادي الفترة؛ lifecycle والتحوط/التكامل والمراجعة لم تُغلق؛ الحالة `Limited` | أكمل سيناريوهات ECL والقياس، hedge rebalancing/termination وOCI recycling، ترحيل قيود الإلغاء والـvectors ومراجعة مستقلة ضمن نطاق معتمد |
| P4 — IFRS 16 | جزئية؛ أضيف تحديد العقد ومكوناته، معدل الخصم/مخصص التفكيك، تعديل وإعادة قياس وإنهاء موثق، انتخاب الإعفاء، البيع وإعادة الاستئجار والتأجير من الباطن، ومخزن PostgreSQL محدود لعقود المستأجر؛ الدورة والقيود ما زالت محدودة | أغلق حياة المستأجر والمؤجر والإعفاء والتعديل ودفتر الأستاذ والإفصاح والاستعادة الإنتاجية ضمن الولاية المعتمدة |
| P5 — IAS 12 وIFRIC 23 | جزئية؛ أضيفت أدلة الضريبة الجارية وحق المقاصة والإفصاح؛ القانون المحلي والإقرار ما زالا للمضيف | اعتمد مصادر المعدلات والولاية، وأغلق الفروق المؤقتة والضريبة الجارية والخسائر/الائتمانات وعدم اليقين والعرض والإفصاح المنطبق، مع مراجعة ضريبية مستقلة |
| P6–P7 — التكامل والأدلة | تحقق جزء من البوابات الآلية؛ لا تزال خريطة المتطلبات والـgolden/failure vectors والتغطية الشاملة مفتوحة | أكمل اختبارات المستهلك والعقود وparity داخل المستودع، واربط كل متطلب بحالة نجاح وسلبية ونتيجة تشغيل مرتبطة بـcommit |
| P8–P10 — المراجعة والإنتاج والقرار | غير منفذة وفق الأدلة المتاحة | احصل على مراجعة مهنية مستقلة، ثم تحقق من الترحيل والاستعادة والأداء في البيئة المستهدفة، وأصدر قراراً موثقاً بالنطاق والقيود |

**ترتيب المسار الحرج:** ثبّت نطاق المعيار والولاية في P1، ثم أكمل P2 إلى P5 معياراً تلو الآخر. بعد كل مرحلة معيارية، حدّث مصفوفة التتبع وسجّل نتائجها. لا يبدأ التقييم المهني النهائي قبل إغلاق P6 وP7، ولا يصدر قرار إنتاج/امتثال قبل P8 وP9 وP10. لا توجد تواريخ تقويمية في الخطة لأن سعة فريق التنفيذ وتوفر المراجع المستقل لم يحددا بعد؛ يعيّن مالك لكل مرحلة قبل جدولة العمل.

**قاعدة الإغلاق:** لا يُوصف المعيار بأنه مكتمل لمجرد نجاح الاختبارات أو ارتفاع التغطية. يجب أن تكون كل متطلبات النطاق المعتمد إما `Verified` بدليل تنفيذ واختبار ومراجعة، أو `OutOfScope` بمبرر وموافقة موثقة. تبقى مسؤوليات المضيف ظاهرة في العقد ولا تتحول إلى `Verified` لمجرد أن الوحدة قبلت قيمتها.

---

## 1. الهدف

تحوّل هذه الخطة الوحدات الأربع من مكونات محاسبية محدودة ومعزولة إلى حزمة معيارية منضبطة وقابلة للتتبع والإنتاج، مع الحفاظ على حتمية النواة وفصل الحكم المحاسبي المضيف عن الحساب الآلي.

النطاق المطلوب:

1. إكمال المسارات المفقودة داخل الوحدات الأربع.
2. توحيد إصدار المعيار والتعديلات والولاية الفعالة.
3. ربط كل capability بوصفة وفقرة وimplementation وtest وevidence.
4. توحيد العقود والتتبع والاختبارات ضمن هذا المشروع دون نقل أو مزامنة مستودعات أخرى.
5. منع ادعاء امتثال كامل قبل مراجعة محاسبية ومالية أو ضريبية مستقلة.

لا تتضمن الخطة:

- تعديل الثوابت المحاسبية في `internal/kernel`.
- اعتماد إصدار معيار جديد دون الموافقة المطلوبة.
- استبدال Judgment المحاسبي بأتمتة غير قابلة للمراجعة.
- ادعاء أن الاختبارات البرمجية تعوض التدقيق المهني.
- حذف أو تخفيف القيود الأمنية أو المعاملاتية أو عزل المستأجرين.

---

## 2. تعريف الاكتمال

لا يُعتبر تنفيذ الدالة وحده اكتمالاً. الاكتمال الحقيقي يحتاج جميع الشروط التالية:

| الشرط | المتطلب |
| --- | --- |
| S1 | النطاق المعلن مطابق للأوامر والمعيار الرسمي والتعديلات السارية |
| S2 | كل requirement له فقرات معياريّة واختبارات مرجعية وحالات سلبية |
| S3 | كل حكم محاسبي أمامه حقلاً واضحاً، provenance، وsource |
| S4 | القياس حتمي، مضبوط الدقة، متوافق العملة، ومتطابق عند إعادة التشغيل |
| S5 | مسار القياس إلى draft إلى posting إلى reversal قابل للتتبع |
| S6 | لا تمر بيانات جزئية أو قيود غير متوازنة أو double posting |
| S7 | اختبارات العقود والتكامل تثبت سلوك الوحدات ضمن المشروع والنطاق المعلنين |
| S8 | الأدلة مرتبطة بـcommit وبيئة وrun ID ونتيجة |
| S9 | مراجعة مهنية مستقلة من مختص في المعايير والمشكلة الضريبية أو التأجير |
| S10 | لا تظهر القدرة ك`Complete` قبل إغلاق booleans وgates |

---

## 3. حالة خط الأساس

تم التحقق حالياً من المشروع الأساسي `accountant_engine`:

- `go test ./... -count=1` و`go vet ./...` ناجحان.
- اختبارات race للوحدات الأربع و`pkg/spi/standards` ناجحة.
- تغطية المشروع 91.4% مقابل حد 80%.
- ملف المعيار يتطلب تهيئة المضيف بالإصدار والتعديلات والتاريخ والولاية قبل تفعيل القدرات المعيارية.
- مستودع `accounting_engine` استُخدم للمقارنة الأولية فقط، وهو خارج نطاق التغييرات.

وبالتالي يكون خط الأساس:

| المستوى | الحالة |
| --- | --- |
| Build | مطلوب التحقق المستمر |
| Unit behavior | موجود جزئياً |
| Golden accounting vectors | غير مكتمل |
| Standard traceability | غير مكتمل |
| Independent professional validation | غير منفذ |
| Production readiness | غير مثبت |

---

## 4. مبادئ التصميم

1. لا تبقى محاسبة الدرجة المختارة أو الحكم المحاسبي داخل الكود بلا مدخل مصادق عليه.
2. ترجع الدوال القياسية قيمة أو خطأاً؛ لا تسكت على اختلافات أو مدخلات ناقصة.
3. مصدر المدخلات والمدخلات المشتقة والفترة ونوع سعر الضريبة أو الإيجار محفوظة في provenance.
4. كل journal هو draft أو output حتمي، ولا ينشئ ترحيلاً مباشراً خارج application service.
5. كل حساب ذو `IdempotencyKey` وpayload fingerprint وsource module وaccount mapping.
6. كل جهد لا ينبغي أن يحل محل النواة؛ لا ينتقل قياس الرصيد إلى الوحدة المعيارية.
7. لا يُدعى أن الاختبار يثبت الامتثال الكامل إذا لم يراجع judgement professionally.
8. تظل وحدات المعايير اختياريّة opt-in ولا تصبح dependency إلزامية للنواة.

---

## 5. مصفوفة المراحل

| المرحلة | الاسم | الهدف | الاعتماديات | Gate |
| --- | --- | --- | --- | --- |
| P0 | حسم خط الأساس | تثبيت commit وبيئة ووثائق المصدر | لا شيء | G10 |
| P1 | توحيد Descriptor والـScope | مصدر واحد لحالة القدرات والوصف المعياري | P0 | G02/G09 |
| P2 | IFRS 15 | إغلاق GAP lifecycle والاختبارات المرجعية | P1 | G01/G04/G10 |
| P3 | IFRS 9 | إغلاق التصنيف وECL والـderecognition والـhedging | P1 | G01/G04/G10 |
| P4 | IFRS 16 | إغلاق Lease lifecycle والـlessor والإفصاحات | P1 | G01/G04/G10 |
| P5 | IAS 12 وIFRIC 23 | إكمال الضريبة المؤجلة والجارية والحالات الضريبة الغامضة | P1 | G01/G04/G10 |
| P6 | تكامل المشروع | توحيد API/SPI والاختبارات ضمن المستودع الأساسي | P2-P5 | G03/G07/G09 |
| P7 | جودة وأدلة | Stress/property/failure/compatibility | P6 | G03/G04/G10 |
| P8 | مراجعة مهنية مستقلة | تدقيق المحاسبة والضريبة والإفصاحات | P7 | G10 |
| P9 | جاهزية الإنتاج | migrations/postgres/recovery/performance/release | P8 | G03/G07/G11 |
| P10 | اعتماد وعدم اعتماد | إصدار قرار صارم | P9 | جميع Gates |

---

## 6. تفصيل المهام

# المرحلة P0 — حسم خط الأساس

### M0-1 تثبيت النسخ المرجعية

- **الهدف:** ربط الخطة بـcommit وbranch وGo وPostgreSQL معروفين.
- **الإجراء:**
  1. تثبيت حالة شجرة عمل المستودع الأساسي وتوثيق أي تغييرات مسبقة خارجه.
  2. تسجيل git HEAD والـstatus وـtoolchain والـPostgreSQL.
  3. حفظ run metadata في ملف جديد مرتبط بالخطة.
  4. تشغيل جميع الاختبارات للوحدات قبل أي تعديل.
- **معايير القبول:**
  - لا توجد تغييرات مخفية غير مسجلة.
  - معرف التشغيل يذكر commit وenvironment وtimestamp.
  - نجاح أو فشل كل أمر موثق ولا يُسجّل خطأً كPass.

### M0-2 تثبيت مصفوفة المصدر المعياري

- **الهدف:** فصل مصدر الحقيقة المعياري عن مصدر التنفيذ.
- **الإجراء:**
  1. إنشاء Requirement IDs للـIFRS وIAS والـIFRIC.
  2. ربط كل ID بالفقرة الرسمية أو موضع المصدر الرسمي المسموح.
  3. إنشاء حقول Edition وAmendments وEffectiveDate وJurisdiction كحقول إلزامية في descriptor.
- **معايير القبول:**
  - لا يُدار ذكر المعيار من نص عام بلا فقرة.
  - لا توجد StandardProfile بنص `Not configured` لبيئة الإنتاج.

# المرحلة P1 — توحيد Descriptor والنطاق

### M1-1 توحيد حالة القدرات

- **الهدف:** إنهاء التناقض بين `Limited/Supported/NotImplemented/Complete`.
- **الإجراء:**
  1. إنشاء حالة موحدة: `NotStarted`, `Limited`, `Supported`, `Verified`, `OutOfScope`.
  2. منع وضع `Complete` إلى أن تكون S1-S10 مغلقة.
  3. توحيد IFRS 15 وIFRS 9 وIFRS16 وIAS12 في المستودع الأساسي.
- **معايير القبول:**
  - لا capability تظهر بتصنيفين متناقضين.
  - كل NotImplemented له owner وphase وreason.
  - لا capability مفقودة من مصفوفة التتبع.

### M1-2 إنشاء API Contract موحد للوحدات

- **الهدف:** مصدر واحد للعقود العامة وDescriptor وPosting وDisclosures.
- **الإجراء:**
  1. مراجعة `pkg/spi/standards`.
  2. إضافة حقول إصدار المعيار والتعديلات وإصدار المدخلات.
  3. منع حقول float في public API القياسية.
  4. ضمان أن كل standard module يعمل بلا ترحيل قبل تهيئة ports.
- **معايير القبول:**
  - go vet وarchitecture pass.
  - لا تغيير كاسر غير موثق في API/SPI.
  - جميع الوحدات تمر CheckDescriptor وUnit Tests.

# المرحلة P2 — IFRS 15

### M2-1 إغلاق تحديد العقد والـfive-step judgment

- **الهدف:** عدم افتراض التزام العقد أو collectibility داخلياً.
- **الملفات:** `modules/ifrs15/workflow.go`, `revenue.go`, `enterprise.go`.
- **الإجراء:**
  1. توسيع `FiveStepAssessment` لحقول source وevidence وeffective date.
  2. اعتبار collectibility/commercial substance enforceability بيانات مضيف موسومة ومراجعة.
  3. رفض جمع inputs مع evidence مفقودة.
- **اختبارات:**
  - contract غير موجود أو غير قابل للتحصيل.
  - حقوق enforceable مفقودة.
  - obligation distinct وseries.
  - حالات متعارضة في evidence.

### M2-2 إغلاق Transaction Price وVariable Consideration

- **الإجراء:**
  1. ترقيم وتوثيق constrained estimate.
  2. إضافة reassessment trigger.
  3. الاحتفاظ بحالة previous estimate وتغييرها القائم على فترة.
  4. منع Rounding الصامت واحتساب balance remainder.
- **اختبارات:**
  - EV وMLA مع probability sum.
  - highly probable constraints.
  - reversal.
  - currency mismatch.
  - negative or fractional rate.

### M2-3 إغلاق Significant Financing

- **الإجراء:**
  1. إثبات اختيار practical expedient ≤ سنة.
  2. إدارة advance vs arrears.
  3. مطابقة schedules إلى contract liability/receivable.
  4. حفظ effective rate والمصدر والعملة والتاريخ.
- **اختبارات:**
  - leap/year and 365-day boundary.
  - sub-day أو zero-term.
  - no component vs significant component.
  - compounding rounding.

### M2-4 إغلاق Contract Modifications

- **الإجراء:**
  1. تغطية separate contract وprospective وcumulative catch-up.
  2. حفظ recognized revenue السابق.
  3. منع تعديل المدخلات التاريخية بعد posting.
  4. أضيف عكس مؤرخ لآخر تعديل prospective أو cumulative catch-up عندما لا تتغير حالة العقد بعد التعديل؛ يعيد الحالة السابقة ومسودة القيد العكسي للـcatch-up.
  5. ما زال عكس separate contract وربط القيود الأصلية/العكسية بمخزن دائم وidempotency غير مغلق؛ يحتاج إلى تكامل التطبيق والمخزن في M2-6.
- **اختبارات:**
  - remaining distinct obligations.
  - one combined performance obligation.
  - SSP allocation.
  - prior recognized amounts.

### M2-5 إغلاق principal/agent وIP royalty

- **الإجراء:**
  1. تحويل المؤشرات إلى host evidence fields بدل boolean بسيط.
  2. إضافة assessment ref ورأي التاريخ.
  3. تنفيذ sales/usage royalty constraint بدقة وفترة.
  4. فصل right of use عن right to access.
  5. أضيف سجل تقييم مؤرخ يسمح بإعادة تقييم الفترة نفسها ويحسب فرق الثابت/الإتاوة، وسجل إلغاء مدعوم بالدليل يمنع أي تقييم لاحق؛ لا ينشئ وحده قيد ترحيل أو عكس.
- **اختبارات:**
  - indicators متعارضة.
  - symbolic vs functional.
  - royalty sale occurred future period.
  - cancellation and reassessment.

### M2-6 إغلاق workflow والإفصاح

- **الإجراء:**
  1. أضيف `modules/ifrs15/postgresstore` فوق جدول المشروع، مع سياق RLS للشركة وحذف منطقي وحفظ/استعادة JSON موثق؛ تحقق تشغيله على PostgreSQL المستهدف واستعادة النسخ ما زال مطلوباً.
  2. تحفظ إيصالات أحداث الاعتراف داخل العقد؛ ترفض دورة العمل فشل الاستعادة والحفظ، وتبقى مفاتيح posting حتمية. تكامل العكس كعملية posting وتحديث العقد داخل تنسيق دائم/مضمون ما زال مطلوباً.
  3. disaggregation وcontract balances وremaining obligations موجودة كبنية إفصاح؛ اعتماد المتطلبات المنطبقة ومتجهات الإفصاح يبقى مطلوباً.
- **معايير قبول المرحلة P2:**
  - G01 وG04 وG10 pass.
  - لا capability كاملة قبل مراجعة IFRS 15 independent.
  - جميع requirements لها golden vectors وfailure vectors.

# المرحلة P3 — IFRS 9

### M3-1 إغلاق تصنيف وتصنيف المعاد تقييمه

- **الإجراء:**
  1. واجهة classification evidence صريحة.
  2. validation لـAC/FVOCI/FVTPL دون إعادة الحكم.
  3. حفظ business model وSPPI refs ومصدرهما وتاريخهما.
  4. رفض فئة غير متحققة أو fields غير مكتملة.
- **اختبارات:**
  - valid classification وmissing evidence.
  - reclassification.
  - initial measurement.
  - transaction cost routing.

### M3-2 إكمال Subsequent Measurement وEIR

- **الإجراء:**
  1. اختبار EIR من cash flows.
  2. stage 3 effective interest على net carrying.
  3. AC/FVOCI/FVTPL routing.
  4. fair value OCI/P&L route.
- **اختبارات:**
  - irregular cash flows.
  - effective interest zero/negative.
  - principal prepayment.
  - modified term.

### M3-3 إكمال General ECL

- **الإجراء:**
  1. source snapshot وhash إلزاميان.
  2. PD/LGD/EAD وscenario weights وdiscount.
  3. Stage1/2/3 boundaries قابلة للتهيئة من مضيف معتمد.
  4. عدم استنتاج SICR/default ذاتياً.
- **اختبارات:**
  - 12-month vs lifetime.
  - stage transfer/cure.
  - credit-impaired stage 3.
  - scenario sum ≠ 100%.
  - expired source snapshot.

### M3-4 إغلاق Derecognition

- **الإجراء:**
  1. أضيفت مدخلات دليل ومصدر وسبب قرار المضيف، مع نتائج full transfer وpartial transfer وno derecognition؛ يبقى تقرير نقل المخاطر والمنافع/السيطرة مسؤولية المضيف.
  2. أضيف تخصيص الرصيد الإجمالي ومخصص الخسارة على القيم العادلة النسبية للنقل الجزئي، وتقييم تعديل جوهري/غير جوهري، وشطب لا يسمح بأن يتجاوز المخصص الرصيد الإجمالي.
  3. أضيف بناء قيد متوازن للربح/الخسارة، وإزالة السماحية، والالتزام بالمقابل عند استمرار الاعتراف، والرصيد المحتفظ به؛ الترحيل والتعافي عبر التطبيق الدائم ما زالا مطلوبين.
- **اختبارات:**
  - full transfer.
  - partial transfer.
  - retained control.
  - modification substantial/non-substantial.
  - write-off.

### M3-5 إغلاق Hedge Accounting

- **الإجراء:**
  1. أضيف تحقق host evidence للتعيين والهدف والنسبة وتأكيد العلاقة الاقتصادية وعدم هيمنة مخاطر الائتمان، وقيد المنهج إلى dollar-offset إذا أجازته السياسة.
  2. أضيف تقييم أحادي الفترة لـfair-value وcash-flow hedge مع رفض حركة لا تعوض الطرف المقابل؛ يبقى قياس الفعالية الكامل/الاختبارات prospective مهمة للمضيف.
  3. OCI recycling.
  4. ineffectiveness P&L and basis adjustment.
  5. إعادة الموازنة والإنهاء وسجل designation الدائم وترحيل القيود غير منفذة.
- **اختبارات:**
  - 80/125 fallback only if adopted policy permits.
  - dollar offset and regression or designated alternative.
  - cash-flow OCI limit.
  - rebalancing/termination.

### M3-6 Independent Model Governance

- **الإجراء:**
  1. independent reviewer identity.
  2. validation report hash.
  3. model activation gate.
  4. approval/rejection with expiry and reassessment.

# المرحلة P4 — IFRS 16

### M4-1 إغلاق Lease identification

- **الإجراء:**
  1. حقول decision وحكم المضيف.
  2. عدم افتراض أن arrangement يحتوي lease دون evidence.
  3. فصل lease/non-lease components.
- **اختبارات:**
  - explicit lease.
  - service agreement.
  - arrangement containing lease.
  - separate components.

### M4-2 Initial measurement

- **الإجراء:**
  1. `NewLeaseContractWithInitialMeasurementEvidence` يحسب القيمة الحالية على Actual/365 من جدول الدفعات ويطلب دليلاً مؤرخاً صالحاً لنوع المعدل ومصدره ومرجعه ومبرر اختياره؛ قرار implicit مقابل IBR يبقى للمضيف.
  2. يدخل أصل حق الاستخدام التكاليف المباشرة الأولية والمدفوعات المسبقة والحوافز ومخصص التفكيك المقاس مع مرجع دليله. تبقى دقة قياس المخصص ومعالجة المقابل/الالتزام للمضيف.
  3. constructor القديم باقٍ للتوافق ويقبل المعدل مباشرة دون evidence؛ لا يعد مدخلاً موثقاً لمتطلب القياس.
- **اختبارات:**
  - اختبار معدل سنوي لفترة سنة واحدة، مخصص التفكيك والمكونات الأخرى، ورفض دليل معدل منتهي أو مخصص بلا مرجع.
  - اختبارات الدفعات الشهرية والمقدمة، ومصادر المعدل المفقودة، ما زالت مطلوبة.

### M4-3 Modification/reassessment/indexation

- **الإجراء:**
  1. أضيف `EvaluateLeaseModification` لتسجيل قرار separate/non-separate المؤرخ من المضيف والتحقق من مصدره ومرجعه وسببه؛ يقيس separate lease جديدة، ويوجه non-separate إلى إعادة القياس.
  2. non-separate يعيد القياس بمعدل مراجع ومؤرخ. في تخفيض النطاق الجزئي يورد المضيف نسبة الانخفاض؛ يعيد المحرك النسبة نفسها من liability وROU ثم يعيد قياس الباقي ويحسب gain/loss.
  3. لا يقرر المحرك انطباق معيار الفصل أو يستنتج قرار المضيف؛ أضيف مسار `EvaluateLeaseTermination` مستقل للإنهاء الكامل بدليل مؤرخ وقيد متوازن. أضيف أيضاً مسار إعادة قياس منفصل وفق سبب الحدث وقواعد 39–43 ومفتاح قيد مستقل. يبقى حفظ سجل الحياة وترحيل القيود وعكسها بالتنسيق الذري مع التطبيق المضيف مفتوحاً.
- **اختبارات:**
  - قرار separate ينشئ عقداً جديداً ويترك العقد الأصلي بلا إعادة قياس؛ قرار non-separate يعيد القياس، وتخفيض النطاق الجزئي ينتج قيداً متوازناً؛ وتتحقق الاختبارات من اختيار المعدل الأصلي أو المراجع وفق سبب إعادة القياس. ترفض البيانات/الأدلة والنسبة الناقصة أو الكاملة.
  - أضيف اختبار إنهاء كامل يرفض evidence المستقبلي وينشئ قيداً متوازناً؛ تختبر إعادة القياس اختيار المعدل الأصلي/المراجع وأدلة السبب، لكن يلزم توسيع vectors للمدفوعات الشهرية والتغيرات الفعلية للمؤشرات والمدفوعات المبنية على الاستخدام.

### M4-4 Lessor accounting

- **الإجراء:**
  1. أضيف منشئ evidence-aware يثبت قرار operating/finance ومصدره ومرجعه وتاريخه ومبرره.
  2. finance lease يشترط معدل implicit مؤرخاً ومصدراً ومبرراً؛ لا يقبل IBR للمؤجر. تستمر الجداول الحالية للدخل المستقيم والاستهلاك وصافي الاستثمار وfinance income.
  3. يبقى تصنيف المخاطر والعوائد وقياس residual وقواعد depreciation وإثباته الدوري مسؤولية المضيف.
- **اختبارات:**
  - يختبر مدخل evidence-aware صحة تصنيف المضيف ومصدر المعدل ورفض IBR كمعدل implicit للمؤجر.
  - تأكيد residual الإيجابي/الصفري، القيود المتكاملة، وجدول تحصيل/استرداد المؤجر ما زالت مطلوبة.

### M4-5 Exemptions

- **الإجراء:**
  1. أضيف منشئ evidence-aware يطلب مصدر ومرجع ومبرر وتاريخ انتخاب المضيف، ويتحقق أن انتخاب short-term على مستوى فئة الأصول وأن low-value على مستوى الإيجار.
  2. تبقى أهلية الإيجار القصير ≤12 شهراً وبلا خيار شراء، وعتبة/تقييم الأصل منخفض القيمة وسياسة الانتخاب مسؤولية المضيف؛ المسار القديم يبقى للتوافق بلا evidence.
- **اختبارات:**
  - تغطي الاختبارات حد 12 شهراً وتثبت رفض low-value election المجمع على فئة الأصول.
  - مستندات مصادر العتبة المحلية وفحص مجموعة الأصول وفترة امتداد الإيجار/الخيارات ما زالت مطلوبة.

### M4-6 Sale-and-leaseback/sublease

- **الإجراء:**
  1. أضيف `EvaluateSaleAndLeasebackWithEvidence`: قرار المضيف بشأن transfer وفق IFRS 15، والقيمة العادلة وPV الإيجار السوقي، كلها تتطلب مصدراً ومرجعاً وتاريخاً ومبرراً.
  2. إذا لم يتحقق البيع، يعترف المسار بتمويل مساوٍ للمتحصلات. إذا تحقق، يحدد ROU بنسبة PV السوقي إلى FV، ويبقي liability عند PV الالتزام، ويصنف فرق off-market مستقلاً كقسط إيجار مسبق أو تمويل إضافي.
  3. صُحح عيب قديم كان يخصم فرق السعر من التزام الإيجار ونسبة ROU. تظل قيود هذه العملية والقياس اللاحق وفق 102A والتقييم القانوني للمضيف.
  4. أضيف `ClassifyAndMeasureSubleaseWithEvidence` لتوثيق قرار operating/finance ونسبة ROU المشطوبة المؤرخة؛ يحسب صافي الاستثمار والربح/الخسارة للجزء المحدد. تبقى نتيجة التصنيف وتخصيص النسبة للمضيف، ولا يوجد جدول تحصيل/إيراد أو lifecycle posting.
- **اختبارات:**
  - sale وno-sale؛ فرق سعر البيع فوق/تحت FV؛ الفرق بين contractual PV وmarket PV؛ ورفض أدلة التقييم الناقصة أو نسبة PV أعلى من FV.
  - اختبار قيد وschedule للتحصيل وقياس lifecycle sublease تبقى مطلوبة.

### M4-7 Durable disclosure and posting

- **الإجراء:**
  1. أضيف `ifrs16.LeaseContractStore` وموائم PostgreSQL للمستأجر: RLS، سياق الشركة، تحقق القياس المحسوب، وحذف منطقي مع منع إعادة استخدام reference.
  2. المخزن لا يحفظ عقود المؤجر/الإعفاء أو التعديلات وسجل حياة lease، ولا يربط حفظ العقد وترحيل القيود في معاملة واحدة؛ تأهيل schema والنسخ والاستعادة في البيئة المستهدفة ما زال مطلوباً.
  3. maturity analysis.
  4. lease expense disclosure.
  5. application-backed posting.

# المرحلة P5 — IAS 12 وIFRIC 23

### M5-1 Tax profiles

- **الإجراء:**
  1. enacted/substantively enacted rates.
  2. effective date and expiry.
  3. jurisdiction and currency.
  4. tax law source/provenance.

### M5-2 Deferred tax

- **الإجراء:**
  1. tax bases لجميع balances.
  2. DTA recognition probable profits.
  3. future reversals.
  4. loss/credit offsets.
- **اختبارات:**
  - taxable/deductible differences.
  - investment property/revaluation.
  - single transaction.
  - unrecognized DTA.

### M5-3 Current tax

- **الإجراء:**
  1. taxable profit adjustments.
  2. jurisdictional tax.
  3. loss and credits.
  4. expected payment/recovery.

### M5-4 IFRIC 23

- **الإجراء:**
  1. unit of account and rationale.
  2. examination assumptions.
  3. probable acceptance.
  4. most likely or expected value.
  5. reassessment trigger.
- **اختبارات:**
  - binary outcome.
  - multiple outcomes.
  - full examination.
  - changes in facts or law.

### M5-5 Presentation and disclosure

- **الإجراء:**
  1. offsetting legally enforceable.
  2. IAS 12.79-88 disclosure.
  3. tax rate reconciliation.
  4. Pillar Two scoped exceptions where applicable.

# المرحلة P6 — تكامل المشروع

### M6-1 تثبيت نطاق التكامل داخل المستودع الأساسي

- `accountant_engine` هو نطاق التنفيذ والمراجعة لهذه الخطة.
- مستودع `accounting_engine` خارج النطاق؛ لا نسخ ولا تعديلات ولا اعتماد عليه كبوابة نجاح.
- لا يتم نسخ كود أو package دون استشارة API/SPI داخل المستودع الأساسي.

### M6-2 Build parity

- التحقق من استخدام العقود العامة من المستهلكين دون استيراد `internal`.
- التحقق من descriptor والتوافق مع snapshot API في المستودع الأساسي.
- اختبار memory وpostgres حسب دعم كل واحد.

### M6-3 عدم تمييز القدرات غير المنفذة

- إزالة `Complete` لIFRS 9 derecognition/hedge/sublease وغير ذلك ما لم تتحقق P2-P5.
- تحديث مصفوفات IFRS وحالة الوحدات.
- توليد diff قبل وبعد لتتبع جميع التعديلات ضمن هذا المستودع.

# المرحلة P7 — الاختبارات والأدلة

### M7-1 Reference golden vectors

- لكل requirement: 3 نجاحات + 3 حالات سلبية + 1 property.
- لكل transition: before/after/rollback.
- لكل currency: home/foreign/FX mismatch.

### M7-2 Property and fuzz tests

- money remains balanced.
- schedules monotonic.
- replay is identical.
- no negative carrying where prohibited.
- no silent rounding.

### M7-3 Fault and concurrency

- posting failure.
- timeout.
- retry.
- duplicate replay.
- payload conflict.
- concurrent state changes.
- rollback leaves no partial state.

### M7-4 Coverage

- لا يُستخدم coverage وحده كقاعدة قبول.
- كل requirement حرج له named test.
- لا يتجاوز Requiremen Critical إلا بنجاح واختبار مرجعي.

# المرحلة P8 — مراجعة مهنية مستقلة

### M8-1 مراجعة محاسبية

- مراجعة IFRS 15 وIFRS9 وIFRS16 من مؤهل مهني مستقل.
- مراجعة النطاق والـjudgments والقياسات والإفصاحات.

### M8-2 مراجعة ضريبية

- مراجعة IAS12 وIFRIC23 وتواريخ النفاذ والولايات القضائية.
- لا يمكن أتمتة tax law ذاتياً كبديل لـprofessional review.

### M8-3 شروط إصدار judgment

- Signed review record.
- scope of review.
- no unresolved critical findings.
- noncritical findings have owner/due date/remediation.

# المرحلة P9 — جاهزية الإنتاج

### M9-1 PostgreSQL/Postgres parity

- migration tests.
- transaction rollback.
- RLS/tenant isolation.
- idempotency uniqueness.
- audit and payload fingerprint.

### M9-2 recovery and operations

- restore.
- replay.
- point-in-time recovery.
- documented RPO/RTO.
- rollback plan.

### M9-3 performance

- load tests.
- SLO baseline.
- no accounting weakens for performance.
- target environment or equivalent evidence.

# المرحلة P10 — القرار

لا تصدر نتيجة `Complete` إذا بقي أي منها:

- missing edition configuration
- missing professional review
- conflicting matrix
- failing critical test
- not verified independent validation
- unresolved data persistence defect
- waiver of a fundamental accounting invariant

---

## 7. جدول المهام القابل للتتبع

| Task | المرحلة | الأولوية | تعريف الإنجاز | اعتماديات |
| --- | --- | --- | --- | --- |
| M0-1 | P0 | Critical | commit/environment/run metadata مثبت | لا شيء |
| M0-2 | P0 | Critical | requirement/paragraph map موجود | M0-1 |
| M1-1 | P1 | Critical | status/capability موحد | M0-2 |
| M1-2 | P1 | High | public contract موحد | M1-1 |
| M2-1..M2-6 | P2 | Critical | IFRS15 vectors/traceability/posting/evidence pass | P1 |
| M3-1..M3-6 | P3 | Critical | IFRS9 vectors/hedge/derecognition pass | P1 |
| M4-1..M4-7 | P4 | Critical | IFRS16 lifecycle/lessor/sublease pass | P1 |
| M5-1..M5-5 | P5 | Critical | IAS12/IFRIC23 vectors and jurisdiction source pass | P1 |
| M6-1..M6-3 | P6 | High | تكامل العقود واختبارات المستهلك والتوافق داخل `accountant_engine`؛ لا يعتمد هذا البند على مستودع آخر | P2-P5 |
| M7-1..M7-4 | P7 | Critical | automated evidence suite pass | P6 |
| M8-1..M8-3 | P8 | Critical | independent professional sign-off | P7 |
| M9-1..M9-3 | P9 | Critical | operational gates pass | P8 |
| M10-1 | P10 | Critical | final readiness decision | P9 |

---

## 8. هيكل ملفات الإضافة المستهدفة

من الأفضل أن يضيف التنفيذ الجديد أو يعدّل فقط الحزم التالية:

```text
pkg/spi/standards/
modules/ifrs15/
modules/ifrs9/
modules/ifrs16/
modules/ias12/
test/contract_parity/
test/external_consumer/
docs/standards/
docs/accounting/
docs/analysis/
docs/evidence/
```

ولا يجوز نقل منطق النواة من `internal/kernel` إلى الوحدات للتمويه على نقص kernel.

---

## 9. أوامر التحقق الإلزامية

أمر خط الأساس في المستودع الأساسي:

```bash
git --no-pager status --short
git --no-pager rev-parse --short HEAD
go version
go test ./... -count=1
```

أوامر مرحلة التنفيذ:

```bash
gofmt -w modules/<standard>
go vet ./modules/<standard>/...
go test -race ./modules/<standard>/... -count=1
go test ./modules/... -count=1
./scripts/verify_architecture.sh
./scripts/check_api_compat.sh
./scripts/check_coverage.sh
```

أوامر تحقق التكامل في المستودع الأساسي:

```bash
go test ./pkg/spi/standards/... ./modules/... -count=1
go test ./test/contract_parity/... -count=1
go test ./test/external_consumer/... -count=1
go test ./test/acid/... -count=1
```

كل أمر يحتاج run log منفصل ومشار إليه في evidence index.

---

## 10. معايير stop/go

### توقف فوري

- فشل حرج محاسبي.
- قيد غير متوازن قابل للترحيل.
- rollback جزئي أو أثر مالي متكرر.
- تعدد currency silent.
- تجاوز tenant/ledger scope.
- تغيير API/SPI بلا migration وcompatibility.
- ادعاء Complete مع missing evidence.
- اختلاف الوصف القديم والجديد دون قرار.

### الاستمرار المسموح

- فشل غير حرج في وثيقة أو formatting.
- فشل test تغطية لا ينطبق على متطلب حرج.
- تحسين documentation دون تغيير behavior.
- تنفيذ المهمة في commit منفصل مع rollback واضح.

### Go النهائي

لا يمنح Go إلا إذا حققت P10:

- جميع Critical requirements في حالة Verified.
- G01-G10 ضروريّة لها Pass.
- G11 pass للبيئة المستهدفة أو Waiver production معتمد.
- independent professional sign-off مكتمل.
- Scope Profile approval مكتمل.
- Public API compatibility pass.

---

## 11. سجل الأدلة المطلوب

لكل مرحلة، يحفظ ملف ARD يحتوي:

1. commit.
2. branch.
3. environment.
4. task IDs.
5. قبل/بعد التعديل.
6. test command.
7. test output path.
8. failure/success.
9. known limitations.
10. reviewer and decision.
11. files changed.

يجب عدم حذف أو تعديل سجل فشل سابق؛ يُضاف تعليق حالة أو remediation record.

---

## 12. مخاطر الخطة

| الخطر | الاحتمال | الأثر | السيطرة |
| --- | --- | --- | --- |
| ادعاء اكتمال قبل sign-off مهني | عالي | حرج | منع Complete؛ gate مستقل |
| توسع التنفيذ إلى مستودع خارج النطاق | منخفض | عالي | حصر التغييرات في `accountant_engine` |
| تنفيذ معتمد على المدخلات غير الكاملة | متوسط | حرج | source/evidence validation |
| منح rates وtax laws خاطئة | متوسط | حرج | tax law source وjurisdiction |
| اختبارات كافية برمجياً لا معيارياً | عالي | حرج | Golden vectors وprofessional review |
| migrations أو persistence تفشل | متوسط | عالي | G07/G11 وPostgreSQL tests |
| API كاسر | متوسط | عالي | compatibility snapshot وexternal consumer |

---

## 13. الخطة التنفيذية المختصرة

الترتيب التالي إلزامي لتقليل المخاطر:

1. P0-P1: baseline, profiles, capability reconciliation.
2. P2-P5: معيار واحد تلو الآخر مع golden vectors.
3. P6: تحقق تكامل العقود والمستهلكين داخل المستودع الأساسي.
4. P7: اختبارات مرجعية وfault/concurrency.
5. P8: مراجعة محاسبية وضريبية مستقلة.
6. P9: production gates وrestore/recovery.
7. P10: إصدار قرار نهائي موثق.

لا تُدمج مراحل في commit واحدة؛ كل مرحلة تحصل على run log وARD مستقل.
