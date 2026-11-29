# تقرير تغطية الاختبارات — `v2.2` (R1–R4)

- **التاريخ:** `2026-11-29`
- **المرجع:** `docs/plans/REMEDIATION_EXECUTION_PLAN_v2.2.md`
- **الالتزام الأساسي:** `bd7b185`
- **نوع الدليل:** قياس محلي جديد؛ لا تُعدّل الأدلة المؤرخة السابقة.

## 1. الملخص

| المؤشر | خط الأساس | بعد التنفيذ |
| :--- | ---: | ---: |
| التغطية الكلية | `86.5%` | `91.4%` |
| دوال `0.0%` نشطة | `32` | `0` |
| دوال `0.0%` مستثناة | `0` | `3` (`NoopObserver.*`) |
| `go test -race ./... -count=1` | `FAIL` | `PASS` |

**أمر التحقق:**

```bash
go test ./... -count=1 -coverprofile=coverage.out
COVERAGE_MIN=90 ./scripts/check_coverage.sh coverage.out
go tool cover -func=coverage.out | awk '$3=="0.0%"'
```

النتيجة: `total coverage: 91.4% (minimum 90%)`؛ الدوال الثلاث المتبقية هي `ObservePosting` و`ObserveReversal` و`ObserveStorageTx` في `pkg/spi/application/observer.go`، وهي أجسام فارغة مستثناة صراحةً في الخطة.

## 2. تغطية الحزم المستهدفة

| الحزمة | قبل | بعد |
| :--- | ---: | ---: |
| `internal/kernel/*` (9 حزم) | `86.5%` إجمالًا | `91.7%` – `100.0%` |
| `internal/orbitals/reporting` | `85.1%` | `91.5%` |
| `internal/orbitals/reporting/taxonomy` | — | `98.3%` |
| `internal/orbitals/consolidation` | `82.9%` | `94.7%` |
| `internal/orbitals/subledgers` | `85.1%` | `88.2%` |
| `internal/orbitals/reconciliation/bank_parsers` | `81.0%` | `96.1%` |
| `modules/ifrs15` | `85.7%` | `90.6%` |
| `modules/ifrs9` | `80.3%` | `90.0%` |
| `modules/ias12` | `85.8%` | `88.0%` |
| `modules/ifrs16` | `90.0%` | `90.0%` |
| `storage/postgres` | `83.7%` | `85.2%` |
| `storage/memory` | `81.8%` | `99.9%` |
| `pkg/sdk` | `87.2%` | `90.1%` |
| `pkg/sdk/templates` | `89.2%` | `89.2%` |

## 3. إصلاح وظيفي مكتشف أثناء R2

كان `ConfirmFiscalYearCloseContext` يتوقف عند `42.7%` لأن `closingLinesMatch` يقارن حقول العملات المؤقتة بـ `Money.Equal`، الذي يرفض العملات الفارغة؛ بينما تُولّد السطور المتوقعة بأسماء عملات مؤقتة غير مملوءة.

أُصلح ذلك بتوحيد الحقول المشتقة (`TransactionAmount`، `FunctionalDebit`، `FunctionalCredit`، `AmountCurrency`، إلخ) قبل المقارنة، مع إعطاء القيم صفرية العملة عملةً فعلية من مبلغ السطر. النتيجة:

- `ConfirmFiscalYearCloseContext`: `42.7%` → `90.7%`.
- `reporting`: `85.1%` → `91.5%`.
- أُضيفت اختبارات لحالات النجاح والتراجع (rollback) وتغييرات حالة السنة والفترات وتاريخ القيد خارج السنة.

## 4. الملاحظات المتبقية

- `subledgers` عند `88.2%`، أي أقل من هدف `90%` الوارد في ملخص خطة R2. معايير القبول التفصيلية للمرحلة مستوفاة (صفر دوال `0.0%`، وكل حزم `modules` ≥ `85%`)، والتغطية الكلية تتجاوز `90%`.
- الفروع المتبقية في `subledgers` إما دفاعية أو تتطلب حالات تكامل دقيقة: تحويلات/interbank وتقارير Treasury، مسارات الأصول الثابتة والإهلاك وانخفاض القيمة، ومحولات `public_arap` المعتمدة على SPI.
- لم تُجرَ أي تغييرات إنتاجية لتقليل منطق محاسبي أو تجاوز ضمانات؛ الإصلاح الوحيد في `closing_engine.go` يصحح مقارنةً خاطئة فقط.

## 5. التحقق المرافق

```text
go test ./... -count=1 -coverprofile=coverage.out              PASS
COVERAGE_MIN=90 ./scripts/check_coverage.sh coverage.out       PASS (91.4%)
go test -race ./... -count=1                                  PASS
./scripts/verify_integrity.sh                                 PASS
./scripts/verify_architecture.sh                              PASS
./scripts/check_api_compat.sh                                 PASS
```
