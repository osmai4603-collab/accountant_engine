# تقرير تحسين الأداء — `v2.2` R5

- **التاريخ:** `2026-11-29`
- **المرجع:** `docs/plans/REMEDIATION_EXECUTION_PLAN_v2.2.md`، المرحلة `R5`
- **الالتزام الأساسي:** `bd7b185`
- **نوع الدليل:** قياس محلي جديد؛ لا تُعدّل الأدلة المؤرخة السابقة.

## 1. التغييرات المطبقة

1. تقليل جولات SQL في مسار PostgreSQL:
   - دمج قفل التسلسل المشترك مع قراءة رأس سلسلة التدقيق في `pgx.Batch` واحد عبر `auditHeadTx`، مع الحفاظ على ترتيب القفل قبل القراءة.
   - دمج عملية `INSERT ... ON CONFLICT` الخاصة بـ idempotency مع قراءة الصف الحالي في `pgx.Batch` واحد في `claimScopedIdempotencyTx`، مع الحفاظ على دلالات `claimed` وتعارض الحمولة و`pgx.ErrNoRows`.
   - لم يُدمج `UPDATE account_moves SET status='posted'` مع إدراج السطور في CTE واحد؛ محفّزات الحالة وترتيب CTE ودالة materialization تجعل ذلك غير آمن. مسار SDK الساخن لا يستدعي هذا الإدراج أثناء النشر على أي حال.
2. تثبيت وضع تنفيذ الاستعلامات:
   - `NewDriverWithOptions` يضبط `ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheStatement`.
   - `pgx v5.12` يستخدم هذا الوضع افتراضيًا؛ التثبيت يمنع تجاوزه عبر DSN، وهو تثبيت سلوك وليس تحسينًا جديدًا بحد ذاته.
3. ضبط تجمع الاتصالات بدون كسر التوافق:
   - أُضيفت الأنواع والدوال `DriverOption` و`WithMaxConns` و`WithMinConns` و`NewDriverWithOptions`.
   - بقي توقيع `NewDriver(ctx context.Context, connectionString string)` كما هو، وتم تحديث `docs/api/v1.snapshot` بإضافات فقط.
4. سد فجوة المراقبة على مستوى Driver:
   - `WithCompanyTx` غير المرتبط بـ `ExecuteWithOptions` يرسل الآن `ObserveStorageTx` باسم العملية `postgres.company_tx`.
   - النطاقات المدمجة لا تُبلغ مرتين.

## 2. أمر القياس

```bash
POSTGRES_URL='postgres://osm@localhost:5432/accounting_test?sslmode=disable&host=/var/run/postgresql' \
POSTING_SLO_WORKERS=16 \
POSTING_SLO_OPS=1000 \
go test -v ./test/benchmark -run '^TestPostingLatencySLO$' -count=1
```

تم ضبط `synchronous_commit = off` على مستوى قاعدة البيانات المحلية أثناء القياس كما هو مطلوب في الخطة، ثم أُعيد الإعداد إلى قيمته الافتراضية بعد تسجيل النتيجة. هذه **حالة قياس محلية غير دائمة** ولا تمثل توصية إنتاجية ولا تُغير ضمانات المتانة في الاختبارات أو الكود.

## 3. النتائج

| المؤشر | القياس السابق | القياس بعد R5 | التحسن النسبي |
| ---: | ---: | ---: | ---: |
| TPS | `87.599` | `149.570` | `+70.7%` |
| P50 | `157.630 ms` | `90.735 ms` | `-42.4%` |
| P95 | `257.913 ms` | `191.352 ms` | `-25.8%` |
| P99 | `1084.576 ms` | `313.603 ms` | `-71.1%` |

الملف المحدّث: `docs/reports/performance_samples.json` (1000 عيّنة).

## 4. القراءة الهندسية

- تحقق تحسن ملموس وقابل للقياس في جميع المؤشرات، خصوصًا `P99` بفضل تقليل الذيل الناتج عن جولات SQL الإضافية.
- أهداف `1000 TPS` و`P50 ≤ 15ms` و`P95 ≤ 50ms` **لم تُتحقق** في هذه البيئة؛ اختبارات SLO في `latency_slo_test.go` ما زالت تُفشل عند تشغيلها صراحةً لأنها تتطلب هذه الحدود.
- السبب المتبقي هو زمن الإدخال/الإخراج المحلي وfsync وضغط PostgreSQL على جهاز التطوير، وليس منطق المعاملة فقط. لا يمكن ادعاء شهادة SLO بهذه الأرقام.
- مع ذلك، معيار قبول الخطةR5 هو «تحسن ملموس موثق + تحديث `performance_samples.json` + عدم تراجع التكافؤ والذرية»، وهذا متحقق؛ حُفظت السجلات الكاملة في مجلد التشغيل المؤقت أثناء التنفيذ (`v22/slo.log` و`r5_regression.log`).

## 5. التحقق من عدم التراجع

```text
go test ./storage/postgres/... -count=1                         PASS
go test ./test/atomic/... ./test/acid/... \
        ./test/contract_parity/... ./test/dr/... -count=1      PASS
./scripts/verify_integrity.sh                                  PASS
./scripts/verify_architecture.sh                               PASS
./scripts/check_api_compat.sh                                  PASS
```
