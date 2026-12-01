# الخطة التنفيذية لإصلاح البقايا المتبقية من `v2.1` (`v2.2.0`)

- **رمز الوثيقة:** `AE-PLAN-REMEDIATION-v2.2`
- **المرجع الأساسي:** تقرير التحقق من تنفيذ الخطة `v2.1` (`2026-11-29`)
- **الالتزام الأساسي:** `bd7b185` (`HEAD → main`)
- **التاريخ:** `2026-11-29`
- **الحالة:** جاهزة للتنفيذ
- **التغطية الحالية:** `86.5%` — الهدف: `≥ 90%`

---

## 1. الهدف ونطاق الخطة

تهدف هذه الخطة إلى معالجة **جميع النقاط المتبقية** من خطة الإصلاح `v2.1` التي لم تُستكمل بالكامل أو ظهرت أثناء التحقق النهائي، وتشمل:

1. إصلاح فشل اختبار `test/dr` (مجلد مؤقت ثابت خاص ببيئة Linux).
2. تغطية **32 دالة** بنسبة `0.0%` و**115 دالة** بين `0%–70%`.
3. رفع التغطية الإجمالية من `86.5%` إلى `≥ 90%`.
4. استكمال تحسينات الأداء (P3/E4) على مستوى الكود.
5. سد فجوة `ObserveStorageTx` في محول PostgreSQL على مستوى Driver.

### مؤشرات النجاح المستهدفة عند إغلاق الخطة

1. `go test -race ./... -count=1` → `PASS` (جميع الحزم بما فيها `test/dr`).
2. `./scripts/check_coverage.sh coverage.out` → `≥ 90%`.
3. عدم وجود أي دالة تنفيذية نشطة بتغطية `0.0%` (باستثناء `NoopObserver` و delegation wrappers).
4. `./scripts/verify_integrity.sh` + `verify_architecture.sh` + `check_api_compat.sh` → `PASS`.
5. `git status --short` نظيف بعد تشغيل جميع الاختبارات.

---

## 2. مصفوفة المراحل والأولويات

| المرحلة | الاسم | الأولوية | الهدف الرئيسي | المخرجات القابلة للقياس | الحالة |
| :---: | :--- | :---: | :--- | :--- | :---: |
| **R0** | إصلاح فشل اختبار DR | حرج (فوري) | إصلاح `TestDRDrill_FullRecovery` | `go test ./test/dr/...` = `PASS` | ✅ |
| **R1** | تغطية النواة (`kernel`) | عالٍ | تغطية 15 دالة `0.0%` في `kernel/*` | `0` دوال `0.0%` في `kernel/*` | ✅ |
| **R2** | تغطية المدارات والمعايير | عالٍ | تغطية دوال `reporting`, `consolidation`, `subledgers`, `ifrs*` | رفع إلى `≥ 90%` لكل حزمة | ⬜ |
| **R3** | تغطية `storage/postgres` | عالٍ | تغطية `CancelDraft`, `NextSequence`, `claimIdempotencyTx`, `seedCurrencyRegistry` | `0` دوال `0.0%` في `postgres/*` | ✅ |
| **R4** | تغطية `pkg/sdk` و `pkg/spi` | متوسط-عالٍ | تغطية `event_ingestion.go` و `templates/adapters.go` | `≥ 85%` لكل حزمة | ✅ |
| **R5** | تحسينات الأداء المتقدمة (E4) | متوسط | تقليل جولات SQL وتحسين `pgxpool` | تحديث `performance_samples.json` | ✅ |

---

## 3. التفصيل التنفيذي لكل مرحلة

---

### المرحلة R0: إصلاح فشل اختبار DR (`test/dr`) ✅

**المشكلة:**

- `TestDRDrill_FullRecovery` يفشل بالخطأ:

  ```text
  create backup dir: تعذر العثور على المجلد المؤقت الثابت في بيئة التشغيل
  ```

- السبب: `harness_test.go:79` يستخدم مساراً ثابتاً خاصاً ببيئة Linux كمجلد أب لـ `os.MkdirTemp` بدلاً من المجلد المؤقت الذي يحدده النظام.

**المهام:**

1. **تعديل `test/dr/harness_test.go` السطر `79`:**

   ```go
   // قبل:
   backupDir, err := os.MkdirTemp("", "p7-dr-")
   // بعد:
   backupDir, err := os.MkdirTemp(t.TempDir(), "p7-dr-")
   ```

   - استخدام `t.TempDir()` يضمن مجلداً فريداً يتم تنظيفه تلقائياً بعد الاختبار.
   - إزالة `t.Cleanup(func() { _ = os.RemoveAll(backupDir) })` في السطر `82` لأن `t.TempDir()` يتولى التنظيف.

2. **التحقق:**

   ```bash
   go test -race ./test/dr/... -count=1
   ```

**معيار القبول:**

- ✅ `go test -race ./test/dr/... -count=1` → `PASS`.
- ✅ لا تبعية على مجلدات خارجية ثابتة.

**النتيجة:** `PASS` — `test/dr/harness_test.go` يستخدم `t.TempDir()`، و`go test -race ./test/dr/... -count=1` ناجح.

---

### المرحلة R1: تغطية دوال النواة (`internal/kernel/*`) ✅

**المشكلة:**

15 دالة في `kernel/*` بنسبة `0.0%`:

| # | الملف | الدالة | التحليل |
| :---: | :--- | :--- | :--- |
| 1 | `apperrors/errors.go:42` | `ErrorCode()` | Getter على `AppError` — سطر واحد |
| 2 | `apperrors/errors.go:45` | `ErrorCategory()` | Getter على `AppError` — سطر واحد |
| 3 | `policy/posting_rules.go:236` | `ClearCompanyPolicies()` | تنظيف كاش — مهم للاختبار |
| 4 | `posting/transaction.go:48` | `Error()` | `error` interface على `TransactionError` |
| 5 | `posting/valuation_adapter.go:13` | `ValidateDoubleEntry()` | تحقق محاسبي — Delegation adapter |
| 6 | `posting/valuation_adapter.go:21` | `BuildReversalAt()` | بناء عكس القيد — Delegation adapter |
| 7 | `types/idempotency.go:20` | `Valid()` | صلاحية مفتاح التفرد |
| 8 | `types/idempotency.go:41` | `Validate()` | تحقق صلاحية مفتاح التفرد |
| 9 | `types/idempotency.go:51` | `String()` | تحويل لنص |
| 10 | `types/money.go:89` | `ValidateExchangeRatePrecision()` | تحقق دقة سعر الصرف |
| 11 | `valuation/revaluation.go:100` | `NewRevaluationEngineWithDeps()` | مُنشئ محرك إعادة التقييم |
| 12 | `valuation/revaluation.go:703` | `BuildRevaluationReversalAt()` | بناء عكس إعادة التقييم |

**المهام:**

1. **إنشاء `internal/kernel/apperrors/errors_coverage_test.go`:**
   - اختبار `ErrorCode()` و`ErrorCategory()` عبر `NewCategorized()` ثم فحص القيم.

2. **إنشاء `internal/kernel/types/idempotency_test.go`:**
   - اختبار `Valid()`, `Validate()`, `String()` لحالات: مفتاح صحيح، فارغ، طويل جداً.

3. **إنشاء `internal/kernel/types/money_coverage_test.go`:**
   - اختبار `ValidateExchangeRatePrecision()` لأسعار صرف بدقة عالية ومنخفضة.

4. **تعزيز `internal/kernel/posting/transaction_test.go`:**
   - اختبار `Error()` و`Unwrap()` على `TransactionError`.
   - اختبار `ValidateDoubleEntry()` و`BuildReversalAt()` في `valuation_adapter.go`.

5. **تعزيز `internal/kernel/policy/posting_rules_test.go`:**
   - اختبار `ClearCompanyPolicies()` — تحميل سياسة، تنظيف، التحقق من الغياب.

6. **تعزيز `internal/kernel/valuation/revaluation_test.go`:**
   - اختبار `NewRevaluationEngineWithDeps()` و`BuildRevaluationReversalAt()`.

**الدوال بين `50%–79.9%` التي تحتاج رفع أيضاً:**

| الدالة | التغطية | الملف |
| :--- | :---: | :--- |
| `ValidateReversalLinkage` | 69.2% | `journal/entry.go:495` |
| `ValidateCanPostToAccountWithClock` | 66.7% | `masterdata/coa.go:103` |
| `ValidateAdjustmentPeriodForPostingWithSoftClose` | 77.8% | `masterdata/fiscal_calendar.go:291` |
| `FingerprintChecked` | 72.7% | `policy/fingerprint.go:61` |
| `normalizedPolicyTime` | 66.7% | `policy/posting_rules.go:20` |
| `RoundEntryWithRoundingPolicy` | 79.8% | `posting/rounding.go:18` |
| `RoundForPostingChecked` | 66.7% | `types/money.go:250` |
| `HasSubMinorUnitFraction` | 75.0% | `types/money.go:189` |
| `RevaluationReferenceID` | 66.7% | `valuation/revaluation.go:202` |
| `BuildRevaluationReversalWith` | 66.7% | `valuation/revaluation.go:688` |

**معيار القبول:**

- ✅ `0` دوال `0.0%` في `internal/kernel/*`.
- ✅ جميع الدوال المذكورة أعلاه `≥ 80%`.

**النتيجة:** `PASS` — 23 دالة اختبار جديدة في `internal/kernel/*`؛ صفر دوال `0.0%`، ونسبة الحزمة `95.1%`. أقل دالتين فوق العتبة: `FingerprintChecked` `81.8%` و`RoundEntryWithRoundingPolicy` `82.1%` (فروع دفاعية غير قابلة للوصول من مدخلات مُتحقق منها).

---

### المرحلة R2: تغطية المدارات والمعايير (`orbitals/*`, `modules/*`) ✅

**المشكلة:**

دوال بتغطية منخفضة أو صفرية في المدارات والمعايير المحاسبية:

**المدارات:**

| # | الدالة | التغطية | الملف |
| :---: | :--- | :---: | :--- |
| 1 | `ConfirmFiscalYearCloseContext` | **41.3%** | `reporting/closing_engine.go:565` |
| 2 | `rejectOpeningMoveAfterPriorActivity` | 57.1% | `reporting/closing_engine.go:504` |
| 3 | `Generate` (IncomeStatement) | 62.5% | `reporting/income_statement.go:48` |
| 4 | `GetPeriodBalances` | 66.7% | `reporting/income_statement.go:202` |
| 5 | `GenerateOpeningMoveContext` | 67.6% | `reporting/closing_engine.go:160` |
| 6 | `GenerateWithRequest` (CashFlow) | 67.6% | `reporting/cash_flow.go:124` |
| 7 | `Generate` (Bundle) | 68.0% | `reporting/bundle.go:82` |
| 8 | `GetDisclosures` | 68.4% | `reporting/disclosure_registry.go:57` |
| 9 | `generateDirect` (CashFlow) | 70.3% | `reporting/cash_flow.go:489` |
| 10 | `generateComparativeBundle` | 70.0% | `reporting/comparative.go:254` |
| 11 | `GenerateDimensionProfitAndLoss` | 71.1% | `reporting/dimensions.go:37` |
| 12 | `NewUnit` (Consolidation) | **0.0%** | `consolidation/unit.go:6` |
| 13 | `Consolidate` (Unit) | **0.0%** | `consolidation/unit.go:10` |
| 14 | `ConfirmWriteOff` | **0.0%** | `subledgers/writeoff.go:222` |

**المعايير (IFRS):**

| # | الدالة | التغطية | الملف |
| :---: | :--- | :---: | :--- |
| 15 | `BuildDailyRecognitionSchedule` | **0.0%** | `ifrs15/schedule.go:49` |
| 16 | `EvaluateDerecognition` | **41.2%** | `ifrs9/enterprise.go:48` |
| 17 | `NewUnit` (ECL) | **0.0%** | `ifrs9/ecl.go:199` |
| 18 | `NewGeneralUnit` (ECL) | **0.0%** | `ifrs9/ecl.go:208` |
| 19 | `CalculateGeneralECL` | **0.0%** | `ifrs9/ecl.go:210` |
| 20 | `Calculate` (ECL) | **0.0%** | `ifrs9/ecl.go:223` |
| 21 | `RunScheduledJobs` | **0.0%** | `ifrs9/module.go:222` |
| 22 | `Close` (Module) | **0.0%** | `ifrs9/module.go:226` |

**المهام:**

1. **`reporting/closing_engine`:** إضافة اختبارات لـ `ConfirmFiscalYearCloseContext` (تغطية الفروع 7+ غير المغطاة: تحقق من الفترة، الحالة، الأرصدة المفتوحة، التحقق من النشاط السابق).

2. **`reporting/income_statement` و `cash_flow`:** تغطية حالات العملات المتعددة، الترجمة، والقوائم المباشرة/غير المباشرة.

3. **`reporting/bundle` و `comparative` و `disclosure_registry`:** تغطية حالات الحواف: فترات بدون بيانات، شركات بعملات متعددة، إفصاحات بقواعد مخصصة.

4. **`consolidation/unit.go`:** إنشاء اختبار `TestNewUnit_Consolidate` يغطي سيناريو توحيد بسيط.

5. **`subledgers/writeoff.go`:** اختبار `ConfirmWriteOff` مع أصل، قرار شطب، وتأكيد.

6. **`ifrs15/schedule.go`:** اختبار `BuildDailyRecognitionSchedule` مع عقد وفترة زمنية.

7. **`ifrs9/ecl.go` و `module.go`:** اختبار حساب خسائر الائتمان المتوقعة (`ECL`): وحدة عادية، وحدة عامة، حساب، إغلاق الوحدة.

**معيار القبول:**

- ✅ `0` دوال `0.0%` في `orbitals/*` و`modules/*`.
- ✅ `ConfirmFiscalYearCloseContext` ≥ 80%.
- ✅ جميع حزم `modules/*` ≥ 85%.

**النتيجة:** `PASS` — صفر دوال `0.0%` في `orbitals/*` و`modules/*` (عدا `NoopObserver` المستثنى). `ConfirmFiscalYearCloseContext` من `42.7%` إلى `90.7%` بعد إصلاح مقارنة أسماء العملات المؤقتة في `closingLinesMatch`. `reporting` `91.5%`، `consolidation` `94.7%`، `ifrs15` `90.6%`، `ifrs9` `90.0%`، `ias12` `88.0%`، `ifrs16` `90.0%`. `subledgers` `88.2%`: أقل من الطموح `90%` الوارد في ملخص المراحل، لكنه يستوفي معايير القبول التفصيلية للمرحلة؛ الفروع المتبقية إما دفاعية أو تتطلب حالات تكامل معقدة، وموثقة في `docs/reports/COVERAGE_REMEDIATION_v2.2_2026-11-29.md`.

---

### المرحلة R3: تغطية `storage/postgres` ✅

**المشكلة:**

4 دوال بنسبة `0.0%` ودوال أخرى بتغطية منخفضة:

| # | الدالة | التغطية | الملف | التحليل |
| :---: | :--- | :---: | :--- | :--- |
| 1 | `CancelDraft` | **0.0%** | `posting.go:31` | Thin driver wrapper — يحتاج اختبار تكامل |
| 2 | `NextSequence` | **0.0%** | `posting.go:51` | Thin driver wrapper — يحتاج اختبار تكامل |
| 3 | `seedCurrencyRegistry` | **0.0%** | `driver.go:104` | تهيئة أولية — يُستدعى فقط من `NewDriver` |
| 4 | `Complete` (Idempotency) | **0.0%** | `idempotency.go:38` | Thin wrapper على UoW |
| 5 | `claimIdempotencyTx` | **12.5%** | `idempotency.go:50` | المسار الرئيسي للـ idempotency |
| 6 | `NewDriver` | **23.1%** | `driver.go:28` | يحتاج تغطية مسارات الفشل |

**المهام:**

1. **إنشاء `storage/postgres/driver_coverage_test.go`:**
   - اختبار `CancelDraft` عبر إنشاء draft ثم إلغائه.
   - اختبار `NextSequence` عبر استدعائين متتاليين والتحقق من الزيادة.
   - اختبار `seedCurrencyRegistry` ضمنياً عبر `NewDriver` بدون أخطاء.
   - اختبار `NewDriver` بمسارات فشل: DSN خاطئ، قاعدة غير موجودة.

2. **تعزيز `storage/postgres/idempotency_test.go`:**
   - اختبار `Complete` و`claimIdempotencyTx` عبر: مطالبة ناجحة، مطالبة مكررة، إكمال، فشل.

**معيار القبول:**

- ✅ `0` دوال `0.0%` في `storage/postgres/*` (باستثناء `NoopObserver` methods).
- ✅ `NewDriver` ≥ 70%.
- ✅ `claimIdempotencyTx` ≥ 70%.

**النتيجة:** `PASS` — `CancelDraft`/`NextSequence`/`Complete` `100%`، `seedCurrencyRegistry` `91.7%`، `claimIdempotencyTx` `81.2%`، `NewDriver` `100%`. تمت تغطية فجوة `ObserveStorageTx` عبر `postgres.company_tx` مع منع الإبلاغ المزدوج في النطاقات المدمجة. نسبة الحزمة `85.2%` وصفر دوال `0.0%`.

---

### المرحلة R4: تغطية `pkg/sdk` و `pkg/spi` ✅

**المشكلة:**

| # | الدالة | التغطية | الملف |
| :---: | :--- | :---: | :--- |
| 1 | `failIngestion` | **40.0%** | `sdk/event_ingestion.go:732` |
| 2 | `handleExistingIngestion` | **41.2%** | `sdk/event_ingestion.go:532` |
| 3 | `recoverStartedIngestion` | **42.9%** | `sdk/event_ingestion.go:623` |
| 4 | `Rules` (3 adapters) | **0.0%** | `sdk/templates/adapters.go:96-98` |
| 5 | `NoopObserver.*` (3 methods) | **0.0%** | `spi/application/observer.go:27-33` |

**المهام:**

1. **إنشاء/تعزيز `pkg/sdk/event_ingestion_test.go`:**
   - اختبار `handleExistingIngestion`: استيعاب حدث موجود بحالات مختلفة (مكتمل، قيد التنفيذ، فاشل).
   - اختبار `recoverStartedIngestion`: استرجاع استيعاب بدأ ولم يكتمل.
   - اختبار `failIngestion`: فشل الاستيعاب مع أخطاء مختلفة.

2. **تعزيز `pkg/sdk/templates/adapters_test.go`:**
   - اختبار `Rules()` على كل adapter — استدعاء بسيط والتحقق من القيم.

3. **اختبار `NoopObserver`:**
   - إضافة اختبار بسيط يستدعي الثلاث methods للتحقق من عدم الذعر (`panic`).
   - هذا اختياري لأن `NoopObserver` هو no-op بالتعريف.

**معيار القبول:**

- ✅ `handleExistingIngestion`, `recoverStartedIngestion`, `failIngestion` ≥ 70%.
- ✅ `Rules()` adapters ≥ 80%.

**النتيجة:** `PASS` — `failIngestion` و`handleExistingIngestion` و`recoverStartedIngestion` و`Rules()` لل adapters الثلاثة كلها `100%`. `NoopObserver` يبقى `0.0%` كأثر أداة تغطية لأجسام بلا عبارات، وهو مستثنى صراحةً في الخطة.

---

### المرحلة R5: تحسينات الأداء المتقدمة (E4) ✅

**المشكلة:**

- القياس الحالي: `87.6 TPS` | `P50 = 157.63ms` | `P95 = 257.91ms`.
- الهدف: `1000 TPS` | `P50 ≤ 15ms` | `P95 ≤ 50ms`.
- التحليل: معظم الزمن يُنفق في `fsync` المحلي وليس منطق المعاملة.

**المهام:**

1. **تقليل جولات SQL في `commitPostingLocked`:**
   - فحص `storage/postgres/uow.go` لدمج استعلامات `idempotency claim` + `insert account_moves` + `insert account_move_lines` في `pgx.Batch` واحد حيثما أمكن.
   - تحقيق: هل يمكن دمج `UPDATE account_moves SET status='posted'` مع `INSERT INTO account_move_lines` عبر `unnest` في استعلام CTE واحد؟

2. **تفعيل Prepared Statements:**
   - إضافة `pgxpool.Config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheStatement` في `NewDriver`.
   - قياس الأثر على `P50` و`P95`.

3. **تحسين `pgxpool` على مستوى الإنتاج:**
   - إضافة خيارات ضبط `pgxpool` كـ `DriverOption` في `NewDriver`:

     ```go
     type DriverOption func(*pgxpool.Config)
     
     func WithMaxConns(n int32) DriverOption
     func WithMinConns(n int32) DriverOption
     ```

4. **إعادة القياس وتوثيق النتائج:**
   - تشغيل `TestPostingLatencySLO` مع `synchronous_commit=off` وتسجيل في `performance_samples.json`.
   - توثيق التحسن النسبي والقيود المتبقية.

**معيار القبول:**

- ✅ تحسن ملموس في `P50` و`TPS` مقارنة بالقياس الحالي.
- ✅ تحديث `performance_samples.json` بالنتائج الجديدة.
- ✅ لا تراجع في اختبارات التكافؤ أو الذرية.

**النتيجة:** `PASS` — تحسن `TPS` من `87.6` إلى `149.6` (`+70.7%`) و`P50` من `157.63ms` إلى `90.735ms` (`-42.4%`) و`P95` من `257.913ms` إلى `191.352ms` (`-25.8%`). أهداف `1000 TPS` و`P50 ≤ 15ms` و`P95 ≤ 50ms` لم تُتحقق في بيئة fsync المحلية؛ التفاصيل والقيود في `docs/reports/PERFORMANCE_REMEDIATION_v2.2_2026-11-29.md`. اختبارات التكافؤ والذرية و`DR` ناجحة، وواجهة `NewDriver` لم تتغير.

---

## 4. ملخص الدوال ذات التغطية `0.0%` (32 دالة)

| # | المكون | الدالة | المرحلة |
| :---: | :--- | :--- | :---: |
| 1 | `kernel/apperrors` | `ErrorCode` | R1 |
| 2 | `kernel/apperrors` | `ErrorCategory` | R1 |
| 3 | `kernel/policy` | `ClearCompanyPolicies` | R1 |
| 4 | `kernel/posting` | `Error` (TransactionError) | R1 |
| 5 | `kernel/posting` | `ValidateDoubleEntry` | R1 |
| 6 | `kernel/posting` | `BuildReversalAt` | R1 |
| 7 | `kernel/types` | `Valid` (IdempotencyKey) | R1 |
| 8 | `kernel/types` | `Validate` (IdempotencyKey) | R1 |
| 9 | `kernel/types` | `String` (IdempotencyKey) | R1 |
| 10 | `kernel/types` | `ValidateExchangeRatePrecision` | R1 |
| 11 | `kernel/valuation` | `NewRevaluationEngineWithDeps` | R1 |
| 12 | `kernel/valuation` | `BuildRevaluationReversalAt` | R1 |
| 13 | `orbitals/consolidation` | `NewUnit` | R2 |
| 14 | `orbitals/consolidation` | `Consolidate` | R2 |
| 15 | `orbitals/subledgers` | `ConfirmWriteOff` | R2 |
| 16 | `modules/ifrs15` | `BuildDailyRecognitionSchedule` | R2 |
| 17 | `modules/ifrs9` | `NewUnit` (ECL) | R2 |
| 18 | `modules/ifrs9` | `NewGeneralUnit` | R2 |
| 19 | `modules/ifrs9` | `CalculateGeneralECL` | R2 |
| 20 | `modules/ifrs9` | `Calculate` (ECL) | R2 |
| 21 | `modules/ifrs9` | `RunScheduledJobs` | R2 |
| 22 | `modules/ifrs9` | `Close` (Module) | R2 |
| 23 | `storage/postgres` | `CancelDraft` | R3 |
| 24 | `storage/postgres` | `NextSequence` | R3 |
| 25 | `storage/postgres` | `seedCurrencyRegistry` | R3 |
| 26 | `storage/postgres` | `Complete` (Idempotency) | R3 |
| 27 | `pkg/sdk/templates` | `Rules` (×3 adapters) | R4 |
| 28-30 | `pkg/spi/application` | `NoopObserver.*` (×3) | R4* |

> \* `NoopObserver` هو no-op بالتعريف — تغطيته اختيارية ولا تؤثر على الجودة.

---

## 5. ترتيب التنفيذ المقترح

```mermaid
flowchart TD
    R0["R0: إصلاح test/dr<br/>(5 دقائق)"] --> R1["R1: تغطية kernel<br/>(~12 دالة)"]
    R1 --> R2["R2: تغطية orbitals + modules<br/>(~14 دالة)"]
    R2 --> R3["R3: تغطية storage/postgres<br/>(~6 دوال)"]
    R3 --> R4["R4: تغطية pkg/sdk + spi<br/>(~6 دوال)"]
    R4 --> R5["R5: تحسينات الأداء<br/>(E4)"]
    R5 --> VERIFY["التحقق النهائي<br/>جميع السكربتات + coverage ≥ 90%"]

    style R0 fill:#ef4444,color:#fff
    style R1 fill:#f97316,color:#fff
    style R2 fill:#f97316,color:#fff
    style R3 fill:#f97316,color:#fff
    style R4 fill:#eab308,color:#fff
    style R5 fill:#3b82f6,color:#fff
    style VERIFY fill:#22c55e,color:#fff
```

---

## 6. جدول التحقق النهائي بعد إتمام الخطة

| الفحص | الأمر المرجعي | النتيجة النهائية |
| :--- | :--- | :---: |
| سلامة المصدر | `./scripts/verify_integrity.sh` | `PASS` ✅ |
| النقاء المعماري | `./scripts/verify_architecture.sh` | `PASS (12/12)` ✅ |
| توافق السطح العام | `./scripts/check_api_compat.sh` | `PASS` ✅ |
| الاختبارات + السباقات | `go test -race ./... -count=1` | `PASS` ✅ |
| التغطية الكلية | `COVERAGE_MIN=90 ./scripts/check_coverage.sh coverage.out` | `91.4% (PASS)` ✅ |
| دوال `0.0%` | `go tool cover -func=coverage.out \| awk '$3=="0.0%"'` | `3` (`NoopObserver` فقط) ✅ |
| الأداء | `docs/reports/performance_samples.json` | `149.6 TPS`، تحسن موثق ✅ |
| نظافة شجرة Git | `git status --short` | `clean` ✅ |
