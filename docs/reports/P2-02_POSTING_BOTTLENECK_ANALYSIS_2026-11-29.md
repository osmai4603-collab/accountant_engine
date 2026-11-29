# P2-02 — تحليل أولي لاختناق مسار Posting

- Commit: `e15acf4f57045009e15151a0799a600b55a3eac6`
- تاريخ القياس: `2026-11-29`
- بيئة profiles: Linux/amd64، Go `1.26.3`، PostgreSQL `16.15` محلي؛ 4 CPUs، Intel Core i7-4610M.
- الحالة: **قيد التحليل**. لا تستخدم هذه المذكرة لإغلاق المهمة؛ خطط SQL وقياسات lock waits لم تُجمع بعد.

## الأدلة المجمعة

1. حمل 16 عاملًا و1000 عملية مع profiles وruntime trace: [`posting_slo_profile.log`](../evidence/2026-11-29-remediation/posting_slo_profile.log)، [`posting_slo_cpu.pprof`](../evidence/2026-11-29-remediation/posting_slo_cpu.pprof)، [`posting_slo_heap.pprof`](../evidence/2026-11-29-remediation/posting_slo_heap.pprof)، [`posting_slo.trace`](../evidence/2026-11-29-remediation/posting_slo.trace)، و[`posting_slo_cpu_top.txt`](../evidence/2026-11-29-remediation/posting_slo_cpu_top.txt).
2. قياس profiled سجل `134.12 TPS`, `P50=104.13ms`, `P95=204.21ms`, `P99=351.09ms`. هذه النتائج متأثرة بالمراقبة، لذلك ليست baseline SLO؛ baseline غير المراقب في تقرير P2-01.
3. في CPU profile تحت الحمل، استهلكت `Syscall6` نحو `24.28%` من عينات CPU، وكانت `pgproto3.chunkReader.Next` ذات cumulative `15.65%`، و`pgxpool.Tx.Exec` cumulative `17.09%`، و`PostingPipeline.PostEntry` cumulative `43.53%`. هذه النسب cumulative متداخلة ولا تجمع حسابيًا؛ الملف لا يثبت وحده انتظار الخادم أو سبب I/O.
4. benchmark منفرد 100 عملية سجل `16.72ms/op`, `171,429 B/op`, `3,244 allocs/op`: [`posting_profile_benchmark.log`](../evidence/2026-11-29-remediation/posting_profile_benchmark.log). وهو قياس توجيهي single-thread وليس حمل قبول.
5. جُمعت خطط SQL `EXPLAIN (ANALYZE, BUFFERS)` بعد تطبيق migrations على schema تحليل فارغ: [`posting_explain_empty_schema.log`](../evidence/2026-11-29-remediation/posting_explain_empty_schema.log). استعلام رأس audit يستخدم `uq_audit_chain_company_sequence`، وقراءة idempotency ومسار تحديث القيد يستخدمان فهارس الشركة/المعرف. تحديث `account_moves` بلا صفوف مطابقة استدعى triggerين statement-level سجلت لهما PostgreSQL `3.058ms` و`3.905ms`؛ لا تمثل هذه الكلفة مسار تحديث لقيد موجود، وتحتاج إعادة قياس ببيانات ممثلة قبل استنتاج أثرها.

## خريطة المسار وملاحظات SQL

المسار الحالي يبدأ بمعاملة وتعيين سياق الشركة، ثم أقفال advisory مرتبة بحسب الحسابات والقيد ومفتاح idempotency؛ ثم تحديث التسلسل، وclaim idempotency عبر batch من عبارتين، تحديث القيد، قراءة رأس سلسلة audit مع قفلها في batch، إدراج audit، إكمال idempotency، ثم commit. مصدر ذلك `storage/postgres/transactions.go`, `pkg/spi/storage/locks.go`, `storage/postgres/uow.go`, `storage/postgres/idempotency.go`, `storage/postgres/audit.go` و`storage/postgres/posting.go`.

للقيد القياسي ذي السطرين، مسار commit وحده يحتوي أربعة lock acquisitions منفصلة إضافة إلى تحديثات التسلسل والقيد والتدقيق وidempotency وحدود المعاملة. هذا عدّ ساكن أولي؛ عدد جولات الشبكة الفعلي غير مثبت بـ tracer، وعمليات قراءة التحقق السابقة للـ commit قد تضيف جولات أخرى. لا يجوز حذف أقفال الحسابات أو الذرية أو التدقيق لتحسين النتيجة.

## النواقص المطلوبة لإغلاق P2-02

- لم تُحفظ بعد `EXPLAIN (ANALYZE, BUFFERS)` ببيانات ممثلة عن استعلامات posting؛ الخطط الحالية على جداول فارغة فقط ولا تثبت اختيار الخطة/الأداء عند حجم بيانات فعلي.
- لم تُقَس SQL round trips لكل posting بقياس مباشر.
- لم يُجمع تقرير `pg_stat_activity`/lock waits/deadlocks أثناء الحمل.
- profile جمع على جهاز التطوير؛ لا يستبدل profile على Target Environment.

لذلك لم يعتمد التقرير تخفيف قفل أو خطوة تحقق. فتح `P2-03` تجربة تجميع الأقفال المبينة أدناه؛ وتبقى قياسات SQL والانتظار مطلوبة لتحديد التحسينات التالية.

## ملاحظة بعد أول تحسين P2-03

بعد توثيق profile، جُرّبت دفعة SQL واحدة لطلبات advisory lock المرتبة في `storage/postgres/uow.go`. لا تزال الدفعة تحافظ على ترتيب target ولا تتجاوز قفلًا أو حد معاملة. اجتازت اختبارات PostgreSQL وatomic وACID وcontract parity في [`p2_03_regression.log`](../evidence/2026-11-29-remediation/p2_03_regression.log). تحسن القياس المحلي غير المراقب من `105.405 TPS / P50 126.951ms / P95 276.512ms` إلى `143.192 TPS / P50 103.486ms / P95 163.698ms`؛ أي `+35.9% TPS` و`-18.5% P50` و`-40.8% P95`. بقيت المؤشرات الثلاثة خارج SLO، لذا `P2-03` مفتوحة وتستمر دورة التحليل.

نتيجة ما بعد التحسين: [`performance_slo_after_lock_batch.log`](../evidence/2026-11-29-remediation/performance_slo_after_lock_batch.log) وعينة [`performance_samples_after_lock_batch.json`](../evidence/2026-11-29-remediation/performance_samples_after_lock_batch.json). بصمة مصدر التجربة في [`p2_03_source_checksum.txt`](../evidence/2026-11-29-remediation/p2_03_source_checksum.txt).

## متابعة على مصدر Multi-Ledger — 2026-11-30

بعد تنفيذ عزل PostgreSQL، أعيدت مجموعة المستودع كاملة مع تشغيل الحزم تسلسليًا لتجنب تنافس extension DDL في قاعدة الاختبار؛ نجحت. أحدث SLO مستقل شغّل 1000 عملية و16 عاملًا على PostgreSQL 16.15 محلي وسجل `84.916 TPS`, `P50=182.145ms`, `P95=226.140ms`, `P99=259.292ms`. بقي الهدف بعيدًا، لذلك لا يعتمد P2-03. تفاصيل القياس في [`performance_slo_multiledger_2026-11-30.log`](../evidence/2026-11-29-remediation/performance_slo_multiledger_2026-11-30.log).

الـCPU/heap/trace السابق من 2026-11-29 يسبق تغييرات Multi-Ledger ولا يمثل المصدر النهائي. وما زالت نواقص P2-02 كما هي: tracer لعدد/مدة جولات SQL، خطط على بيانات ممثلة، وقياس lock waits/`pg_stat_activity` تحت حمل. النتيجة الحالية تؤكد فشل SLO فقط ولا تفسر وحدها سبب التراجع؛ لا يُستنتج منها موضع الاختناق الجديد.
