# جرد مسارات الترحيل — R0 إلى R4

- **المعرّف:** `AE-PLAN-POSTING-AUTHORITY-001 / R0`
- **تاريخ الجرد:** 2026-12-06 (Asia/Aden)
- **الالتزام المسجل:** `51beb4b19016622e40cf610823b15c17af237b5b`
- **الفرع:** `main`
- **Go:** `go1.26.3 linux/amd64`، والموديول يطلب `go 1.26.0` مع `toolchain go1.26.3`
- **نطاق الجرد:** شجرة `accountant_engine` كاملة، مع بحث إضافي في `accountant_platform` عن مستهلكي واجهات الترحيل.
- **حالة التنفيذ:** اكتملت R0–R4 ضمن نطاق المستودع؛ اجتازت مجموعة Go الكاملة وحارس المعمارية وفحص API والنزاهة وrace للحزم المتأثرة بما فيها PostgreSQL.

## نتيجة baseline قبل التعديل

عند بدء الجرد، لم تكن هناك تعديلات tracked. كان الملفان التاليان untracked وموجودين مسبقاً من المستخدم:

- `docs/analysis/ACCOUNTANT_ENGINE_ARCH_REMEDIATION_PLAN_VALIDATION_2026-12-06.md`
- `docs/plans/POSTING_AUTHORITY_REMEDIATION_EXECUTION_PLAN_2026-12-06.md`

| الأمر | النتيجة المسجلة |
|---|---|
| `go test ./... -count=1` | PASS. شملت النتيجة `storage/postgres` و`test/contract_parity`؛ استغرقتا 63.514s و80.770s على التوالي. |
| `./scripts/verify_architecture.sh` | PASS بجميع القواعد الست. |
| `./scripts/verify_integrity.sh` | FAIL في شرط `doc.go` فقط: `modules/ifrs15/postgresstore` و`modules/ifrs16/postgresstore`. اجتاز `gofmt` و`go vet ./...` و`go mod verify` و`go mod tidy` وفحص عدد الاعتماديات. |
| `./scripts/check_api_compat.sh` | FAIL قبل المقارنة: قائمة الحزم تستخدم `github.com/osmai4603-collab/accounting_engine/...` بينما `go.mod` يعرّف `github.com/osmai4603-collab/accountant_engine`. لم يتغير API snapshot. |
| `./scripts/verify_kernel_baseline.sh /tmp/ae-posting-r0-baseline` | جزئي وغير صالح كبوابة كاملة في هذه البيئة. اجتاز تنسيق النواة واختبار وحدات النواة واختبار race للنواة، ثم تعثر full-repo وArchitecture Guard وexternal consumer على رفض الوصول إلى مقبس PostgreSQL أو cache Go للقراءة فقط. اختبارات fuzz تعثرت عند إنشاء corpus تحت `/home/osm/.cache/go-build`، وأُوقف السكربت قبل اكتماله. |

لم تُنسب إخفاقات السكربت الموسع إلى تغييرات، إذ لم يكن هناك أي تعديل وقت تشغيله. اختلف سلوكه عن `go test ./... -count=1` المباشر الناجح. لم يُضبط `POSTGRES_URL`؛ الاختبارات تستخدم افتراضياً Unix socket في `/var/run/postgresql`. سجلات التشغيل التفصيلية موجودة في `/tmp/ae-posting-r0-baseline/logs/`.

## مسارات كتابة الترحيل

### استدعاءات محرك التوافق ذات المرفقات

| الرمز | المستدعي / المسار | المرفق والأثر | التحقق والتخزين الحالي |
|---|---|---|---|
| `P-ARAP-POST` | `ReceivableLedger.PostInvoiceEntryContext` و`PayableLedger.PostInvoiceEntryContext` ← `postInvoiceEntryContext` في `internal/orbitals/subledgers/control_accounts.go` | `open_line_create` typed mutation لإنشاء `subledger_open_lines.line_data`. | يتحقق المسار من الشركة والطرف والحساب والعملة والمبلغ الوظيفي، ويتحقق Kernel من القيد والسياسة والفترة. يخزن SDK القيد والتدقيق وIdempotency وسطر OpenLine في التزام واحد؛ الاستعادة بعد unknown outcome تسبق إعادة قراءة الحساب. يسمح Kernel بحساب control فقط لهذه mutation وبمطابقة `ControlAccountID` مع السطر. |
| `P-WRITEOFF` | `ReceivableLedger.WriteOffAtomic` و`PayableLedger.WriteOffAtomic` في `internal/orbitals/subledgers/writeoff.go` | `open_line_writeoff` typed CAS على `subledger_open_lines.line_data`. | منقول في R2. يسبق قراءة السطر فحص replay، ويشترط التخزين تطابق `ExpectedData` قبل حفظ القيد والسطر والتدقيق وIdempotency. واجهات التحضير/التأكيد منفصلة ولا تنفذ ترحيلاً. |
| `P-DEPRECIATION` | `FixedAssetLedger.DepreciateAssetAtomic` و`DepreciateAssetAdjustingAtomic` في `internal/orbitals/subledgers/fixed_assets.go` | `fixed_asset_update` typed CAS على `fixed_assets.asset_data`. | Kernel يتحقق من القيد والحسابات والفترة؛ CAS يحدّث الأصل في الالتزام نفسه. مفتاح idempotency يسبق قراءة الأصل. بيانات موافقة القيد المعدل محفوظة في `JournalEntry` وتُنقل من/إلى نموذج التوافق. |
| `P-ASSET-OPS` | `DisposeAssetAtomic` و`ImpairAssetAtomic` و`PostImpairmentAtomic` و`CapitalizeCWIPAtomic` في `fixed_assets.go` | `fixed_asset_update` typed CAS. | منقول في R3. يحفظ القيد والأثر على الأصل ذرياً؛ لكل عملية مفتاح ثابت أو معطى صريح، واختبارات SDK تغطي تحديث الأصل والرفض قبل الحفظ. |
| `P-REVALUATION` | `FixedAssetLedger.RevalueAssetAtomic` في `internal/orbitals/subledgers/asset_revaluation.go` | `fixed_asset_update` typed CAS. | منقول في R3؛ تحفظ العملة والتاريخ والمرجع/المبلغ ضمن intent والسجل، ويعيد retry النتيجة الأصلية قبل قراءة حالة الأصل. |

قبل النقل كانت المواضع الوحيدة غير الاختبارية التي تستدعي `PostEntryWithAttachmentContext` أو `PostEntryWithOpenLineContext` هي الملفات المذكورة أعلاه. بعد النقل، فحص `internal/` و`pkg/` لا يجد استدعاءات إنتاجية للمحرك أو مرجع `*posting.Engine` خارج حزمة التوافق؛ لا توجد استدعاءات إضافية معروفة في مستودعات `accountant_platform` التابعة للمشروع. يحافظ حارس `R3f` على هذا الشرط.

### مسارات التأكيد المنفصلة

إضافة إلى الدوال ذات اللاحقة `Atomic`، ما زالت واجهات التحضير والتأكيد التالية موجودة وتنفذ كتابة Subledger منفصلة بعد استلام `postedEntryID`:

- `PrepareWriteOff` / `ConfirmWriteOff` في `writeoff.go`.
- `MonthlyDepreciationContext` / `ConfirmDepreciationContext`.
- `DisposeAssetContext` / `ConfirmDisposalContext`.
- `ImpairAssetContext` / `ConfirmImpairmentContext`.
- `RevalueAssetContext` / `ConfirmRevaluationContext`.

دوال التأكيد تقرأ القيد المرحّل وتتحقق منه ثم تحفظ حالة Subledger؛ ليست هي التي تحفظ القيد. بُنى `JournalEntry` التي تضع `Status: Posted` فيها هي قيم متوقعة للمقارنة، وليست كاتب قيد بديل.

### مسار IFRS 9 المحال إلى المضيف

`modules/ifrs9/versioned.go:PostVersionedECL` يقبل `ECLPostingApplication` يقدمه المضيف؛ لا يوجد تنفيذ له داخل هذه الشجرة، لذلك لا يمكن فرض Kernel عليه من هنا. وُسم هذا المسار legacy deprecated، بينما يوفر IFRS 9 مسارين موصى بهما: `PostVersionedECLThroughApplication` يستعمل `publicapplication.Service`، و`Module.PostVersionedECL` يستعمل `StandardPostingCapability`. الـ `defaultStandardPoster` في `pkg/spi/standards/posting.go` يبني المسودة ثم يستدعي `app.Post`، الذي يمر عبر SDK وKernel Pipeline. يختبر المستودع هذين المسارين بوحدات/ports؛ لا يوجد adapter مضيف فعلي لواجهة legacy. يظل ربط المضيف legacy خارج نطاق هذه الخطة كما تحدد أعمال IFRS اللاحقة في §6، ولا يعاد تصميم IFRS هنا.

## استخدامات `postingcompat`

- **تنفيذ ترحيل:** لا تستدعي ملفات الإنتاج `postingcompat.Engine` بعد R2/R3. يبقى المحرك والأنواع للتوافق والاختبارات، ويحظر الحارس إضافة مستدعٍ إنتاجي جديد.
- **عقود قراءة وتقارير وتحويل:** `internal/orbitals/reporting/*` و`pkg/sdk/year_end_closing.go` يقرؤون `postingcompat.JournalEntry` أو يحولونه. هذه الاستعمالات لا تستدعي Engine ولا تُحذف ضمن نقل سلطة الكتابة.
- **نماذج بيانات Subledger:** ملفات `internal/orbitals/subledgers/*` تستعمل أنواع `postingcompat` في أسطر القيود وعقود القراءة/التحقق. وجود الحزمة لا يثبت وحده وجود مسار كتابة.
- **حالة Posted:** موضع تعيين الحالة داخل محرك التوافق هو `postingcompat.Engine.PostEntryWithAttachmentContext`. تعيينات `Posted` في `storage/memory` و`storage/postgres` تتم في مسار التخزين؛ وتعيين Kernel Pipeline يتم في `internal/kernel/posting/pipeline.go`. تعيين IFRS 9 المذكور أعلاه حالة محلية بعد تفويض المضيف.

## حد المعاملة كما هو مطبق

1. `pkg/sdk/application.go` يركب `internal/kernel/posting.PostingPipeline` ويهيئ منفذ التنفيذ `applicationService.executePosting`.
2. الـ Pipeline يتحقق ويختم القيد ثم ينادي المنفذ. للترحيل ذي mutation typed، يتجاوز SDK تخصيص sequence السابق ويرسل `PostingCommit` وmutation معاً إلى `AtomicPostingMutationWriter`; PostgreSQL يخصص التسلسل ويكتب القيد والمرفق والتدقيق وIdempotency على `pgx.Tx` نفسه، وMemory يستعيد التسلسل والحالة من snapshot عند الفشل. المسارات الاعتيادية بلا mutation ما زالت تستخدم `Sequences.NextSequence` قبل `CommitPosting`؛ أثرها خارج نقل المرفقات R2/R3.
3. `storage/postgres/posting.go` يفتح معاملة عبر `ExecuteWithOptions` ما لم يجد معاملة فعالة في السياق. `postgresUnitOfWork.CommitPostingWithMutations` يثبت القيد والمرفق وIdempotency والتدقيق داخل وحدة العمل نفسها، من دون معاملة متداخلة.
4. `storage/memory` يطبق القيد وmutations الذرية ضمن الحالة نفسها، ويحفظ OpenLine وFixedAsset كـ JSON مع rollback snapshot. على المضيف أن يقرأ ويكتب هذه الجداول عبر مستودع Subledger المتصل بالمخزن نفسه؛ لا يوجد داخل هذه الشجرة مستودع PostgreSQL تطبيقي لواجهات Subledger.
5. بالمقابل، `postingcompat.Engine` ينفذ المرفقات أولاً، يغيّر الحالة إلى Posted، ثم يستدعي `EngineStore.SavePosted`. `atomicTx` الحالي لا يحمل `pgx.Tx`: `Exec` يعيد خطأ، و`QueryRow` يعيد صف خطأ، و`CustomMutation` يستدعي callback على `state` من دون آلية rollback. لذلك اسم `AtomicTransaction` لا يثبت الذرية بين القيد والمرفق.

## بوابات R0 إلى R4

تم توثيق baseline ومسارات الكتابة واستخدامات التوافق وحد Kernel-to-Storage. نُقل write-off في R2 وبقية المسارات الداخلية المعروفة في R3. أُضيف اختبار عقد مشترك لـMemory وPostgreSQL يثبت rollback وإعادة المحاولة بعد unknown outcome، إضافة إلى اختبارات Kernel/SDK لـAR/AP والأصول.

نتائج R4 النهائية: `go test ./... -count=1` PASS على Go 1.26.3، و`verify_architecture.sh` و`check_api_compat.sh` و`verify_integrity.sh` PASS دون تغيير snapshot. اجتاز `go test -race` Subledgers وSDK وMemory وPostgreSQL وcontract parity. عقد mutation المشترك يغطي rollback قبل التدقيق، replay بعد unknown outcome، وطلبين متزامنين بالمفتاح نفسه. أضيف `doc.go` إلى حزمتَي IFRS 15/16 لإغلاق شرط النزاهة. واجهة IFRS 9 legacy مفوضة إلى المضيف ومهملة؛ المسارات القياسية في الوحدة تمر عبر خدمة التطبيق/Kernel، ولا يوجد تنفيذ مضيف legacy داخل المستودع.

