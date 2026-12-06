# ADR: عقد ترحيل مرفقات دفتر الأستاذ

- **المعرّف:** `ADR-AE-POSTING-ATTACHMENTS-001`
- **الحالة:** مقبول ومطبق (Accepted / Implemented).
- **التاريخ:** 2026-12-06
- **مرتبط بالخطة:** `AE-PLAN-POSTING-AUTHORITY-001`، المراحل R1–R4

## السياق

يجب أن يمر الترحيل عبر `internal/kernel/posting.PostingPipeline` وأن يلتزم القيد والمرفق وIdempotency والتدقيق داخل معاملة التخزين ذاتها. `postingcompat.LedgerAttachment` يقبل callback عامّاً، بينما `postingcompat.atomicTx` لا يملك معاملة PostgreSQL ولا يضمن rollback مع `EngineStore.SavePosted`. كما أن `UnitOfWork` الحالي لا يعرض مخزن Subledger.

منافذ `storage.PostingWriter.CommitPosting` و`storage.UnitOfWorkRunner` تبقيان مالك المعاملة في Adapter. إضافة المرفق إلى `context.Context` وحدها، أو استخدام `AtomicTransaction` دون transaction handle فعلي، لا تحقق هذا العقد.

## الخيارات

| الخيار | الذرية | توافق العقود | الاختبار والتشغيل |
|---|---|---|---|
| إضافة حقل attachment إلى `PostingCommit` | ممكنة إذا استهلكه `CommitPosting` داخل معاملته | تغيير حقل في struct عام قد يكسر literals غير المسماة، ويغير شكل الحمولة العامة | واضح للمحولين لكن يوسع كل رسالة Commit |
| إضافة قدرة اختيارية typed على Adapter بجانب `PostingWriter` | ممكنة مع تنفيذ ميثود واحد داخل transaction scope نفسه | `PostingWriter` و`UnitOfWork` و`PostingCommit` الحالية تبقى كما هي؛ الإضافة SPI جديدة فقط | يتيح عقداً مشتركاً لـMemory وPostgreSQL ورفضاً مغلقاً عند غياب القدرة |
| callback أو SQL مخزن في السياق | غير مثبتة؛ قد تنفذ خارج المعاملة أو تفتح معاملة متداخلة | قد تتجنب تغيير الواجهة ظاهرياً | غير قابلة لتدقيق نوع الكتابة، وتخالف حدود عدم تسريب SQL/الـ callback |

## القرار

اعتماد **قدرة اختيارية typed على Adapter**، مع الأجزاء التالية:

1. تعريف `PostingMutation` كأمر قيمة محدود الأنواع، لا callback. الأنواع المطلوبة في P0 هي إنشاء OpenLine، تحديث OpenLine بمقارنة الحالة المتوقعة، وتحديث FixedAsset بمقارنة الحالة المتوقعة. يحمل الأمر هوية الشركة والسجل والبيانات المسلسلة الموجودة أصلاً في أعمدة `jsonb`؛ ولا يحمل SQL أو تنفيذ دالة.
2. تعريف منفذ SPI اختياري `AtomicPostingMutationWriter` إلى جانب `PostingWriter`, بعملية واحدة تستقبل `PostingCommit` ومجموعة أوامر typed. كل Adapter يرفض المرفقات إن لم يدعم هذه القدرة؛ ممنوع الرجوع تلقائياً إلى الكاتب القديم.
3. إضافة تمثيل داخلي للأمر إلى تدفق `PostingPipeline` و`PostOptions`، ثم تحويله في نقطة composition داخل SDK إلى منفذ التخزين الاختياري. لا يستورد Kernel حزمة `pkg/spi` ولا يعيد قواعد المحاسبة في Adapter.
4. تضمين هوية الأمر وحمولته في بصمة طلب Kernel وIdempotency. إعادة الطلب بالمفتاح والبصمة نفسيهما تعيد القيد ولا تعيد تطبيق mutation؛ المفتاح نفسه وحمولة مختلفة ينتج conflict.
5. في PostgreSQL، ينفذ Adapter أوامر mutation على `pgx.Tx` نفسه الذي يثبت القيد وIdempotency والتدقيق. عند وجود mutation typed، يتجاوز SDK تخصيص sequence السابق؛ يخصص PostgreSQL التسلسل داخل المعاملة نفسها، وتُنفذ mutation مع تحقق صفوف CAS قبل إنهاء Idempotency ثم Commit. أي خطأ يؤدي إلى rollback كامل، ويعاد استخدام transaction scope قائم بلا nested Unit of Work. مسارات الترحيل الاعتيادية بلا mutation تحتفظ بمسار التسلسل السابق.
6. في Memory، تحفظ حالة القيد والمرفقات ضمن owner/قفل transaction واحد مع rollback snapshot. يجب على المضيف ربط مستودع Subledger للقراءة بصفوف `subledger_open_lines` و`fixed_assets` ذاتها، حتى يرى التغييرات في العملية التالية.
7. لا يسمح Kernel بحساب control ضمن أهلية الحساب العامة؛ أضيف فحص ضيق يسمح به فقط مع `open_line_create` typed mutation، ومع تطابق الحساب والطرف مع بيانات الأمر وسطر القيد.
8. تحفظ حقول اعتماد القيد المعدل (`AdjustmentAuthorized`, `AdjustmentApprovalReference`, `ApprovedBy`, `ApprovedAt`) في نموذج Kernel حتى لا تضيع عند تحويل `postingcompat.JournalEntry` إلى القيد canonical.

لا يتطلب الأمر تغيير جداول PostgreSQL: `subledger_open_lines.line_data` و`fixed_assets.asset_data` موجودان. ينفذ OpenLine create إدخالاً جديداً ويستخدم write-off والأصول CAS على بيانات JSONB المتوقعة، مع قيد الشركة والهوية في `WHERE`. نفّذ R2/R3 اختبارات PostgreSQL فعلية؛ وتظل قراءة صفوف Subledger من خلال مخزن المضيف مرتبطة بالجداول نفسها.

## الضمانات المطلوبة

- Kernel وحده يتحقق من القيد ويختمه؛ Storage يكتب نتيجة التحقق والأمر كما استلمه.
- فشل المرفق أو القيد أو التدقيق أو Commit قبل الالتزام يترك القيد والتسلسل وIdempotency/Audit والمرفق بلا أثر دائم.
- unknown outcome بعد نجاح Commit يعاد حله من Idempotency، ولا يعاد mutation.
- اختلاف هوية الشركة أو فشل CAS يمنع الالتزام، ولا يوجد مسار dual-write.
- لا تُحذف نماذج `postingcompat` اللازمة للتقارير والقراءة خلال هذه الخطة.

## أدلة التنفيذ

- اختبار عقدي مشترك لـMemory وPostgreSQL على commit + OpenLine mutation + idempotency وunknown-outcome replay.
- حقن فشل mutation بعد بدء PostgreSQL transaction ثم قراءة مباشرة تؤكد عدم وجود القيد أو المرفق أو سجل Idempotency/Audit.
- حقن unknown outcome بعد Commit وإعادة المفتاح نفسه للتحقق من نتيجة واحدة وعدم تطبيق المرفق مرتين.
- اختبارات محولات تغطي فشل CAS وفشل audit وفشل mutation وrollback، مع اختبار unknown-outcome PostgreSQL.
- اختبارات SDK تثبت رفض الفترة المغلقة والحساب غير المؤهل والحساب control غير المطابق قبل حفظ صف Subledger.
- `scripts/verify_architecture.sh` يحظر استدعاء Engine الإنتاجي ويختبر scanner بfixture سلبي وإيجابي.

## أثر التوافق

يبقى `PostingWriter` و`PostingCommit` و`UnitOfWork` دون تغيير. تضاف أنواع وواجهة اختيارية إلى `pkg/spi/storage`، وتضاف إلى alias العام لـ`JournalEntry` حقول مواءمة موافقات القيد المعدل حتى تبقى البيانات السابقة محفوظة. هذه حقول عامة إضافية موثقة؛ لا تُحذف أو تغيّر حقول حالية. أصلح `check_api_compat.sh` ليقرأ module من `go.mod`، ويُشغّل على snapshot الحالي دون تحديثه. إذا ظهرت إزالة أو signature change، تُوقف بوابة R4 حتى تُراجع منفصلة.

## حد واجهة المضيف في IFRS 9

`modules/ifrs9.PostVersionedECL` يقبل `ECLPostingApplication` ينفذه المضيف؛ لا يوجد تنفيذ لهذا المنفذ في هذا المستودع، ولذلك لا يستطيع هذا القرار إثبات سلوك تكامل خارجي. أبقينا الواجهة للتوافق ووسمنا الدالة `PostVersionedECL` بأنها deprecated. المساران الموصى بهما (`PostVersionedECLThroughApplication` و`Module.PostVersionedECL`) يرسلان القيد إلى خدمة التطبيق أو `StandardPostingCapability` الافتراضية، التي تنشئ draft ثم تستدعي `app.Post` عبر Kernel Pipeline. يتوقف ضمان هذا القرار عند حد المضيف؛ ترحيل مستهلك خارجي للواجهة legacy يحتاج قرار تكامل منفصلاً، ولا يدخل ضمن P0 الخاص بمرفقات Subledger.

