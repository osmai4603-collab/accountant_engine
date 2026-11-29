# P2-01 — خط أساس SLO محلي للرأس الحالي

- Run ID: `RUN-20261129-REMEDIATION-P1` (قياس تابع بعد اجتياز P1)
- Commit المقاس: `e15acf4f57045009e15151a0799a600b55a3eac6` قبل تغييرات P2
- وقت القياس: `2026-11-29T20:02:01Z`
- بيئة القياس: Linux/amd64؛ Go `1.26.3`؛ PostgreSQL server/client tools `16.15`؛ جهاز تطوير Intel Core i7-4610M، 4 CPUs وقرابة 15.5 GiB RAM؛ PostgreSQL محلي معزول عبر Unix socket.
- قاعدة البيانات: أنشئت من الصفر للاختبار، وامتداد `pgcrypto` في `public`. إعدادات PostgreSQL التفصيلية والتخزين ليست مواصفات إنتاج.
- الحمل: PostgreSQL adapter، 16 عاملًا، 1000 عملية posting، سطران للقيد كما في harness.
- الإحماء/التكرارات: لا يطبق harness إحماءً منفصلًا؛ هذه إعادة واحدة. مدة العمل المقاسة 9.487 ثانية. تُسجل هذه الحدود كما نفذها harness ولا تُفسر كقياس بيئة هدف.
- حدود SLO بعد قرار المالك: `1000 TPS`, `P50≤15ms`, `P95≤50ms`.

## النتيجة الفعلية

| المؤشر | القياس | الحد | الحالة |
| --- | ---: | ---: | --- |
| TPS | 105.405 | ≥1000 | Fail |
| P50 | 126.951 ms | ≤15 ms | Fail |
| P95 | 276.512 ms | ≤50 ms | Fail |
| P99 | 337.669 ms | لا يوجد حد معتمد منفصل | مقاس، بلا حكم |

الأمر القابل لإعادة التشغيل:

```bash
POSTGRES_URL='<isolated PG16>' POSTING_SLO_WORKERS=16 POSTING_SLO_OPS=1000 \
go test -v ./test/benchmark -run '^TestPostingLatencySLO$' -count=1
```

المخرجات: [`performance_slo.log`](../evidence/2026-11-29-remediation/performance_slo.log)، [`RUN_METADATA.md`](../evidence/2026-11-29-remediation/RUN_METADATA.md)، والعينة غير المراقبة في [`performance_samples_p2_01.json`](../evidence/2026-11-29-remediation/performance_samples_p2_01.json). ملف [`performance_samples.json`](performance_samples.json) يعكس القياس الأحدث بعد تجربة تحسين P2-03. قياس profile منفصل لأن أدوات profiling تؤثر في التوقيت: [`posting_slo_profile.log`](../evidence/2026-11-29-remediation/posting_slo_profile.log) و[`performance_samples_profiled.json`](../evidence/2026-11-29-remediation/performance_samples_profiled.json).

## القرار والحدود

SLO فشل محليًا، ولم تُخفض الحدود. هذه بيئة تطوير وليست هدف إنتاج معتمدًا؛ أكدت الجهة المالكة أن Target Environment وملف الحمل المتوقع لم يُحددا بعد. لا شهادة أداء للإنتاج ولا قرار إصدار ينتج عن هذا القياس. يلزم لاحقًا ضبط الإحماء والتكرارات ضمن بروتوكول قياس معتمد، ثم القياس على بيئة الهدف.
