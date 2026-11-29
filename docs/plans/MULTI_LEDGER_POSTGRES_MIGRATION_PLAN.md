# خطة migration وإثبات Multi-Ledger لـ PostgreSQL

- القرار: المستخدم أقر دخول Multi-Ledger في النطاق وصرح صراحة بترحيل schema ضمن شروطه في 2026-11-29.
- الحالة: التنفيذ والتحقق على PostgreSQL 16.15 مؤقت مكتملان لشروط العزل والـ parity الموثقة أدناه؛ full suite وrace وexternal host checks الحالية نجحت. لم تُطبق migration على أي قاعدة تشغيل أو إنتاج.
- النطاق: جداول القيود، الأسطر، الأرصدة، idempotency، audit/checkpoints، إقفالات السنة، تسلسل اليومية، public-event idempotency ومابّات أحداث الدفتر وسياسات RLS وسجل الدفاتر فقط؛ لا تغيير غير مرتبط.
- الترحيل: `202611290001_multiledger_scoping.sql` مع migration عكسي محروس.

## التغيير المنفذ

1. أضيف `ledger_id NOT NULL` إلى `account_moves`, `account_move_lines`, `account_balances`, `posting_idempotency`, `financial_audit_logs`, `external_audit_checkpoints`, `year_end_closings` و`public_event_ingestions`. البيانات الموجودة تسند إلى `primary`، والكتابات الجديدة تستخدم `app_current_ledger_id()` داخل المعاملة.
2. أنشئ `company_ledgers` مع backfill لـ`primary` لكل شركة. أول استعمال لدفتر غير أساسي يسجل وقت الإنشاء والفاعل وحدث `ledger.created` في معاملة العملية الأولى. `primary` يظل ضمنيًا للتوافق التاريخي.
3. أصبحت مفاتيح idempotency، checkpoints، balances، year-end closings، audit sequence/hash، public-event ingestion وفهرس رقم اليومية تشمل ledger. أضيفت مفاتيح FK مركبة تمنع ربط السطور أو التراجع أو idempotency بنتيجة من دفتر آخر، وسجل FK للدفتر. أضيف `ledger_journal_sequences` لعزل أرقام اليومية. عند rollback تُدمج قيمة primary في `journals.current_sequence` قبل حذف الجدول.
4. أضيف `app.current_ledger_id` وسياسات RLS للجداول متعددة الدفاتر ومابّات public-event ذات `ledger_id` السابق، مع شروط ledger صريحة في استعلامات القراءة والتعديل الحرجة حتى لا يعتمد العزل على RLS وحده أو على صلاحية الاتصال. الربط القديم ذي `ledger_id=''` يظل alias للتوافق مع primary فقط.
5. تغير trigger materialized balances ومسارات posting/reversal/audit/idempotency/closing/public-event والقراءات والتقارير لتعمل داخل ledger النشط. تحديث إعداد mapping للحدث يكتب سجل `event.mapping_saved` في نفس transaction؛ fault injection يثبت rollback للاثنين عند فشل audit. لم يعاد حساب hash التاريخي؛ كل دفتر جديد يبدأ سلسلة مستقلة.
6. اختبارات PostgreSQL وMemory تغطي posting/reversal والقراءة والتقارير والأرصدة/idempotency/audit/fault rollback وRLS ومابّات الأحداث ومنع cross-ledger. اختبارات Memory تشمل reversal فعلية واختبار رفض reversal من دفتر آخر.

## سلامة migration والرجوع

- قبل تطبيق أي قاعدة قائمة: نسخة احتياطية موثقة قابلة للاستعادة، فحص constraints والحجم، counts للقيود/الأسطر/الأرصدة/audit، فحوص التوازن، وتدقيق grants لدور التطبيق.
- الاختبار المحلي يطبق up على schema جديد، ويقارن counts للقيود والأسطر والأرصدة وسجل التدقيق قبل/بعد down ثم up مع بقاء البيانات المحاسبية، ويختبر refusal عند وجود دفتر غير primary. اختبار Multi-Ledger يفحص materialized balances بعد posting/reversal.
- down يرفض إذا وجد أي `ledger_id <> 'primary'` في سجل الدفاتر أو أي جدول متعدد الدفاتر. وإلا يدمج تسلسل primary، يعيد المفاتيح والسياسات السابقة، ويحذف أعمدة metadata والجداول الجديدة. عند وجود بيانات غير primary يكون recovery عبر forward fix أو استعادة نسخة؛ لا ننفذ rollback فاقدًا.
- لم يجر أي تعديل على قاعدة إنتاج أو بيانات مستخدم.

## مخاطر لم تحسم قبل تطبيق الإنتاج

1. حجم قواعد الهدف ومدة القفل غير معروفين. إضافة الأعمدة والمفاتيح/FK والفهارس والتحقق داخل migration transaction قد تحجب الكتابة أو تستهلك مساحة كبيرة. يلزم inventory وقياس lock duration وتحديد نافذة صيانة أو تصميم online expand/contract قبل أي تطبيق إنتاجي.
2. migration runner يلف migration في transaction؛ `CREATE INDEX CONCURRENTLY` غير متاح بهذا المسار. لا يمكن الجزم بسلامة downtime الإنتاجي دون قياس حجم حقيقي وخطة تشغيل.
3. `create_app_role.sql` يترك DML لسياسة grants الخاصة بالنشر. لم يحدد دور/منح الإنتاج؛ يجب أن يقر DBA منحًا تسمح لدور التشغيل باستخدام `company_ledgers` و`ledger_journal_sequences` والكتابات اللازمة للجداول الجديدة قبل تشغيل النسخة. اختبارات superuser لا تثبت صلاحيات الإنتاج.
4. سجل الدفاتر المتاح يسجل الهوية ووقت الإنشاء والفاعل. لا توجد واجهة عامة لإنشاء/تعديل إعدادات ledger أو عملة/سياسة محاسبية خاصة به؛ لم تضف هذه الوظائف لأنها غير معرفة في ADR P12-01. يلزم قرار منتج مستقل إذا كانت مطلوبة.

## حالة التحقق الحالية

- Pass: PostgreSQL 16.15 مؤقت — posting/reversal، عزل القراءة والتقارير والأرصدة، المفتاح نفسه عبر دفترين، audit مستقل، rollback ذري للفشل، materialized balances، RLS بدور غير مالك، وعزل مابّات الأحداث بين ledger IDs.
- Pass: down/up يحافظ على counts للقيود/الأسطر/الأرصدة/audit، ويرفض الرجوع بوجود دفتر secondary.
- Pass: Memory — عزل القيود والأرصدة/idempotency والتدقيق، reversal، ورفض reversal عبر الدفاتر.
- Pass: كامل `go test -p 1 ./... -count=1 -skip='^TestPostingLatencySLO$'`، race suite، external consumer مع PostgreSQL host journey، vet، architecture، source integrity، وAPI compatibility؛ الأدلة الحالية في `docs/evidence/2026-12-01-capability/`.
- Fail: أحدث SLO غير المراقب بعد تجميع تعيين سياق PostgreSQL ووسوم التشخيص — `90.538 TPS`, P50 `171.748ms`, P95 `201.358ms`, P99 `296.208ms` مقابل الأهداف المعتمدة؛ تفاصيل التشغيل في `docs/evidence/2026-12-01-p2/`.
- لم يكتمل: فحوص `pg_dump`/restore على قاعدة هدف وإثبات grants لدور التشغيل؛ قاعدة الإنتاج ونسختها وسياسة grants غير معروفة.
- لا تدعي هذه الحالة جاهزية إنتاجية أو مراجعة IFRS/IAS مستقلة أو اعتماد GO/NO-GO.
