-- Rollback is intentionally refused once any non-primary ledger exists.
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM company_ledgers WHERE ledger_id <> 'primary')
 OR EXISTS (SELECT 1 FROM account_moves WHERE ledger_id <> 'primary')
 OR EXISTS (SELECT 1 FROM account_move_lines WHERE ledger_id <> 'primary')
 OR EXISTS (SELECT 1 FROM account_balances WHERE ledger_id <> 'primary')
 OR EXISTS (SELECT 1 FROM posting_idempotency WHERE ledger_id <> 'primary')
 OR EXISTS (SELECT 1 FROM financial_audit_logs WHERE ledger_id <> 'primary')
 OR EXISTS (SELECT 1 FROM external_audit_checkpoints WHERE ledger_id <> 'primary')
 OR EXISTS (SELECT 1 FROM year_end_closings WHERE ledger_id <> 'primary')
 OR EXISTS (SELECT 1 FROM public_event_ingestions WHERE ledger_id <> 'primary')
 OR EXISTS (SELECT 1 FROM ledger_journal_sequences WHERE ledger_id <> 'primary') THEN
  RAISE EXCEPTION 'cannot roll back Multi-Ledger migration while non-primary ledger data exists';
 END IF;
END $$;
UPDATE journals j SET current_sequence=GREATEST(j.current_sequence, COALESCE((
 SELECT MAX(s.current_sequence) FROM ledger_journal_sequences s
 WHERE s.company_id=j.company_id AND s.journal_id=j.id AND s.ledger_id='primary'),0));
DROP TABLE IF EXISTS ledger_journal_sequences;
ALTER TABLE public_event_ingestions DROP CONSTRAINT IF EXISTS fk_public_event_ingestions_registry;
ALTER TABLE public_event_ingestions DROP CONSTRAINT IF EXISTS public_event_ingestions_pkey;
ALTER TABLE public_event_ingestions ADD CONSTRAINT public_event_ingestions_pkey PRIMARY KEY(company_id, source_system, idempotency_key);
ALTER TABLE year_end_closings DROP CONSTRAINT IF EXISTS fk_year_end_closings_registry;
ALTER TABLE year_end_closings DROP CONSTRAINT IF EXISTS year_end_closings_pkey;
ALTER TABLE year_end_closings ADD CONSTRAINT year_end_closings_pkey PRIMARY KEY(company_id, fiscal_year_id);
ALTER TABLE external_audit_checkpoints DROP CONSTRAINT IF EXISTS fk_external_audit_checkpoints_registry;
ALTER TABLE external_audit_checkpoints DROP CONSTRAINT IF EXISTS external_audit_checkpoints_pkey;
ALTER TABLE external_audit_checkpoints ADD CONSTRAINT external_audit_checkpoints_pkey PRIMARY KEY(company_id);
ALTER TABLE financial_audit_logs DROP CONSTRAINT IF EXISTS fk_financial_audit_logs_registry;
DROP INDEX IF EXISTS uq_audit_chain_company_sequence;
DROP INDEX IF EXISTS uq_audit_chain_previous_hash;
DROP INDEX IF EXISTS uq_audit_chain_current_hash;
CREATE UNIQUE INDEX uq_audit_chain_company_sequence ON financial_audit_logs(company_id, sequence_number);
CREATE UNIQUE INDEX uq_audit_chain_previous_hash ON financial_audit_logs(company_id, previous_log_hash);
CREATE UNIQUE INDEX uq_audit_chain_current_hash ON financial_audit_logs(company_id, current_log_hash);
ALTER TABLE posting_idempotency DROP CONSTRAINT IF EXISTS fk_posting_idempotency_registry;
ALTER TABLE posting_idempotency DROP CONSTRAINT IF EXISTS fk_posting_idempotency_entry_ledger;
ALTER TABLE posting_idempotency DROP CONSTRAINT IF EXISTS posting_idempotency_pkey;
ALTER TABLE posting_idempotency ADD CONSTRAINT posting_idempotency_pkey PRIMARY KEY(company_id, scope);
DROP INDEX IF EXISTS uq_posting_idempotency_company_operation_key;
CREATE UNIQUE INDEX uq_posting_idempotency_company_operation_key ON posting_idempotency(company_id, operation, idempotency_key);
ALTER TABLE account_balances DROP CONSTRAINT IF EXISTS fk_account_balances_registry;
ALTER TABLE account_balances DROP CONSTRAINT IF EXISTS account_balances_pkey;
ALTER TABLE account_balances ADD CONSTRAINT account_balances_pkey PRIMARY KEY(company_id, account_id, fiscal_period_id, currency_id);
ALTER TABLE account_moves DROP CONSTRAINT IF EXISTS fk_account_moves_registry;
ALTER TABLE account_moves DROP CONSTRAINT IF EXISTS fk_account_moves_reversal_ledger;
ALTER TABLE account_move_lines DROP CONSTRAINT IF EXISTS fk_account_move_lines_registry;
ALTER TABLE account_move_lines DROP CONSTRAINT IF EXISTS fk_account_move_lines_move_ledger;
ALTER TABLE account_moves DROP CONSTRAINT IF EXISTS uq_account_moves_company_ledger_id;
DROP INDEX IF EXISTS uq_move_journal_number;
CREATE UNIQUE INDEX uq_move_journal_number ON account_moves(company_id, journal_id, entry_number) WHERE entry_number > 0;
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['company_ledgers','account_moves','account_move_lines','account_balances','posting_idempotency','financial_audit_logs','external_audit_checkpoints','year_end_closings','public_event_ingestions','public_event_account_mappings'] LOOP
  EXECUTE format('DROP POLICY IF EXISTS tenant_isolation_policy ON %I',t);
 END LOOP;
END $$;
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['account_moves','account_move_lines','account_balances','posting_idempotency','financial_audit_logs','external_audit_checkpoints','year_end_closings','public_event_ingestions'] LOOP
  EXECUTE format('CREATE POLICY tenant_isolation_policy ON %I USING(company_id=app_current_company_id()) WITH CHECK(company_id=app_current_company_id())',t);
 END LOOP;
END $$;
DROP TABLE IF EXISTS company_ledgers;
ALTER TABLE account_moves ALTER COLUMN ledger_id SET DEFAULT 'primary';
ALTER TABLE account_move_lines ALTER COLUMN ledger_id SET DEFAULT 'primary';
ALTER TABLE account_balances ALTER COLUMN ledger_id SET DEFAULT 'primary';
ALTER TABLE posting_idempotency ALTER COLUMN ledger_id SET DEFAULT 'primary';
ALTER TABLE financial_audit_logs ALTER COLUMN ledger_id SET DEFAULT 'primary';
ALTER TABLE external_audit_checkpoints ALTER COLUMN ledger_id SET DEFAULT 'primary';
ALTER TABLE year_end_closings ALTER COLUMN ledger_id SET DEFAULT 'primary';
ALTER TABLE public_event_ingestions ALTER COLUMN ledger_id SET DEFAULT 'primary';
DROP FUNCTION IF EXISTS app_current_ledger_id();
ALTER TABLE account_moves DROP COLUMN ledger_id;
ALTER TABLE account_move_lines DROP COLUMN ledger_id;
ALTER TABLE account_balances DROP COLUMN ledger_id;
ALTER TABLE posting_idempotency DROP COLUMN ledger_id;
ALTER TABLE financial_audit_logs DROP COLUMN ledger_id;
ALTER TABLE external_audit_checkpoints DROP COLUMN ledger_id;
ALTER TABLE year_end_closings DROP COLUMN ledger_id;
ALTER TABLE public_event_ingestions DROP COLUMN ledger_id;
CREATE POLICY tenant_isolation_policy ON public_event_account_mappings USING(company_id=app_current_company_id()) WITH CHECK(company_id=app_current_company_id());
