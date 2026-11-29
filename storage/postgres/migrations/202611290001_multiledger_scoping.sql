-- Multi-Ledger isolation. Existing company data is assigned to the legacy
-- `primary` ledger by non-destructive defaults/backfill.
CREATE OR REPLACE FUNCTION app_current_ledger_id() RETURNS varchar AS $$
    SELECT COALESCE(NULLIF(current_setting('app.current_ledger_id', true), ''), 'primary')::varchar
$$ LANGUAGE SQL STABLE;

CREATE TABLE IF NOT EXISTS company_ledgers (
    company_id uuid NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    ledger_id varchar(64) NOT NULL CHECK (length(btrim(ledger_id)) > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL DEFAULT '',
    PRIMARY KEY (company_id, ledger_id)
);
INSERT INTO company_ledgers(company_id, ledger_id, created_by)
SELECT id, 'primary', 'migration:legacy-primary' FROM companies
ON CONFLICT DO NOTHING;

ALTER TABLE account_moves ADD COLUMN IF NOT EXISTS ledger_id varchar(64) NOT NULL DEFAULT 'primary';
ALTER TABLE account_move_lines ADD COLUMN IF NOT EXISTS ledger_id varchar(64) NOT NULL DEFAULT 'primary';
ALTER TABLE account_balances ADD COLUMN IF NOT EXISTS ledger_id varchar(64) NOT NULL DEFAULT 'primary';
ALTER TABLE posting_idempotency ADD COLUMN IF NOT EXISTS ledger_id varchar(64) NOT NULL DEFAULT 'primary';
ALTER TABLE financial_audit_logs ADD COLUMN IF NOT EXISTS ledger_id varchar(64) NOT NULL DEFAULT 'primary';
ALTER TABLE external_audit_checkpoints ADD COLUMN IF NOT EXISTS ledger_id varchar(64) NOT NULL DEFAULT 'primary';
ALTER TABLE year_end_closings ADD COLUMN IF NOT EXISTS ledger_id varchar(64) NOT NULL DEFAULT 'primary';
ALTER TABLE public_event_ingestions ADD COLUMN IF NOT EXISTS ledger_id varchar(64) NOT NULL DEFAULT 'primary';
ALTER TABLE account_moves ALTER COLUMN ledger_id SET DEFAULT app_current_ledger_id();
ALTER TABLE account_move_lines ALTER COLUMN ledger_id SET DEFAULT app_current_ledger_id();
ALTER TABLE account_balances ALTER COLUMN ledger_id SET DEFAULT app_current_ledger_id();
ALTER TABLE posting_idempotency ALTER COLUMN ledger_id SET DEFAULT app_current_ledger_id();
ALTER TABLE financial_audit_logs ALTER COLUMN ledger_id SET DEFAULT app_current_ledger_id();
ALTER TABLE external_audit_checkpoints ALTER COLUMN ledger_id SET DEFAULT app_current_ledger_id();
ALTER TABLE year_end_closings ALTER COLUMN ledger_id SET DEFAULT app_current_ledger_id();
ALTER TABLE public_event_ingestions ALTER COLUMN ledger_id SET DEFAULT app_current_ledger_id();

-- Ensure every stored ledger has an auditable registry row, without changing
-- existing accounting facts or historical audit hashes.
INSERT INTO company_ledgers(company_id, ledger_id, created_by)
SELECT company_id, ledger_id, 'migration:legacy-backfill' FROM (
 SELECT company_id, ledger_id FROM account_moves UNION SELECT company_id, ledger_id FROM account_balances
 UNION SELECT company_id, ledger_id FROM posting_idempotency UNION SELECT company_id, ledger_id FROM financial_audit_logs
 UNION SELECT company_id, ledger_id FROM external_audit_checkpoints UNION SELECT company_id, ledger_id FROM year_end_closings
 UNION SELECT company_id, ledger_id FROM public_event_ingestions
) ledgers ON CONFLICT DO NOTHING;

-- Composite ownership constraints prevent a line, reversal, or idempotency
-- result from referencing an entry in another ledger.
ALTER TABLE account_moves ADD CONSTRAINT uq_account_moves_company_ledger_id UNIQUE(company_id, ledger_id, id);
ALTER TABLE account_moves ADD CONSTRAINT fk_account_moves_reversal_ledger FOREIGN KEY(company_id, ledger_id, reversed_move_id) REFERENCES account_moves(company_id, ledger_id, id) ON DELETE RESTRICT;
ALTER TABLE account_move_lines ADD CONSTRAINT fk_account_move_lines_move_ledger FOREIGN KEY(company_id, ledger_id, move_id) REFERENCES account_moves(company_id, ledger_id, id) ON DELETE RESTRICT;
ALTER TABLE account_moves ADD CONSTRAINT fk_account_moves_registry FOREIGN KEY(company_id, ledger_id) REFERENCES company_ledgers(company_id, ledger_id) ON DELETE RESTRICT;
ALTER TABLE account_move_lines ADD CONSTRAINT fk_account_move_lines_registry FOREIGN KEY(company_id, ledger_id) REFERENCES company_ledgers(company_id, ledger_id) ON DELETE RESTRICT;

DROP INDEX IF EXISTS uq_move_journal_number;
CREATE UNIQUE INDEX uq_move_journal_number ON account_moves(company_id, ledger_id, journal_id, entry_number) WHERE entry_number > 0;

ALTER TABLE account_balances DROP CONSTRAINT IF EXISTS account_balances_pkey;
ALTER TABLE account_balances ADD CONSTRAINT account_balances_pkey PRIMARY KEY(company_id, ledger_id, account_id, fiscal_period_id, currency_id);
ALTER TABLE account_balances ADD CONSTRAINT fk_account_balances_registry FOREIGN KEY(company_id, ledger_id) REFERENCES company_ledgers(company_id, ledger_id) ON DELETE RESTRICT;

ALTER TABLE posting_idempotency DROP CONSTRAINT IF EXISTS posting_idempotency_pkey;
ALTER TABLE posting_idempotency ADD CONSTRAINT posting_idempotency_pkey PRIMARY KEY(company_id, ledger_id, scope);
DROP INDEX IF EXISTS uq_posting_idempotency_company_operation_key;
CREATE UNIQUE INDEX uq_posting_idempotency_company_operation_key ON posting_idempotency(company_id, ledger_id, operation, idempotency_key);
ALTER TABLE posting_idempotency ADD CONSTRAINT fk_posting_idempotency_entry_ledger FOREIGN KEY(company_id, ledger_id, entry_id) REFERENCES account_moves(company_id, ledger_id, id) ON DELETE RESTRICT;
ALTER TABLE posting_idempotency ADD CONSTRAINT fk_posting_idempotency_registry FOREIGN KEY(company_id, ledger_id) REFERENCES company_ledgers(company_id, ledger_id) ON DELETE RESTRICT;

DROP INDEX IF EXISTS uq_audit_chain_company_sequence;
DROP INDEX IF EXISTS uq_audit_chain_previous_hash;
DROP INDEX IF EXISTS uq_audit_chain_current_hash;
CREATE UNIQUE INDEX uq_audit_chain_company_sequence ON financial_audit_logs(company_id, ledger_id, sequence_number);
CREATE UNIQUE INDEX uq_audit_chain_previous_hash ON financial_audit_logs(company_id, ledger_id, previous_log_hash);
CREATE UNIQUE INDEX uq_audit_chain_current_hash ON financial_audit_logs(company_id, ledger_id, current_log_hash);
ALTER TABLE financial_audit_logs ADD CONSTRAINT fk_financial_audit_logs_registry FOREIGN KEY(company_id, ledger_id) REFERENCES company_ledgers(company_id, ledger_id) ON DELETE RESTRICT;

ALTER TABLE external_audit_checkpoints DROP CONSTRAINT IF EXISTS external_audit_checkpoints_pkey;
ALTER TABLE external_audit_checkpoints ADD CONSTRAINT external_audit_checkpoints_pkey PRIMARY KEY(company_id, ledger_id);
ALTER TABLE external_audit_checkpoints ADD CONSTRAINT fk_external_audit_checkpoints_registry FOREIGN KEY(company_id, ledger_id) REFERENCES company_ledgers(company_id, ledger_id) ON DELETE RESTRICT;

ALTER TABLE year_end_closings DROP CONSTRAINT IF EXISTS year_end_closings_pkey;
ALTER TABLE year_end_closings ADD CONSTRAINT year_end_closings_pkey PRIMARY KEY(company_id, ledger_id, fiscal_year_id);
ALTER TABLE year_end_closings ADD CONSTRAINT fk_year_end_closings_registry FOREIGN KEY(company_id, ledger_id) REFERENCES company_ledgers(company_id, ledger_id) ON DELETE RESTRICT;

-- Per-ledger journal numbering while retaining legacy journals.current_sequence.
CREATE TABLE ledger_journal_sequences (
    company_id uuid NOT NULL,
    ledger_id varchar(64) NOT NULL,
    journal_id uuid NOT NULL,
    current_sequence bigint NOT NULL DEFAULT 0 CHECK(current_sequence >= 0),
    PRIMARY KEY(company_id, ledger_id, journal_id),
    FOREIGN KEY(company_id, ledger_id) REFERENCES company_ledgers(company_id, ledger_id) ON DELETE RESTRICT,
    FOREIGN KEY(company_id, journal_id) REFERENCES journals(company_id, id) ON DELETE RESTRICT
);
INSERT INTO ledger_journal_sequences(company_id, ledger_id, journal_id, current_sequence)
SELECT company_id, 'primary', id, current_sequence FROM journals ON CONFLICT DO NOTHING;

-- Ledger-aware idempotency for inbound events; existing records remain primary.
ALTER TABLE public_event_ingestions DROP CONSTRAINT IF EXISTS public_event_ingestions_pkey;
ALTER TABLE public_event_ingestions ADD CONSTRAINT public_event_ingestions_pkey PRIMARY KEY(company_id, ledger_id, source_system, idempotency_key);
ALTER TABLE public_event_ingestions ADD CONSTRAINT fk_public_event_ingestions_registry FOREIGN KEY(company_id, ledger_id) REFERENCES company_ledgers(company_id, ledger_id) ON DELETE RESTRICT;

-- Balance materialization is ledger-keyed, so posting one ledger cannot
-- increment another ledger's snapshot.
CREATE OR REPLACE FUNCTION update_account_balance_on_posting()
RETURNS trigger AS $$
DECLARE unperioded_move record;
BEGIN
 SELECT id INTO unperioded_move FROM new_rows WHERE status='posted' AND period_id IS NULL LIMIT 1;
 IF FOUND THEN
  RAISE EXCEPTION 'Posted move % has no fiscal period', unperioded_move.id USING ERRCODE='check_violation';
 END IF;
 INSERT INTO account_balances(company_id,ledger_id,account_id,fiscal_period_id,currency_id,period_debit,period_credit)
 SELECT totals.company_id,posted.ledger_id,totals.account_id,posted.period_id,company.functional_currency,
        SUM(totals.debit_minor::numeric/power(10::numeric,currency.minor_units)),
        SUM(totals.credit_minor::numeric/power(10::numeric,currency.minor_units))
 FROM (SELECT id AS move_id,company_id,ledger_id,period_id FROM new_rows WHERE status='posted') posted
 JOIN LATERAL (
  SELECT lines.company_id,lines.ledger_id,lines.account_id,
         SUM(lines.functional_debit_minor) AS debit_minor,SUM(lines.functional_credit_minor) AS credit_minor
  FROM account_move_lines lines WHERE lines.move_id=posted.move_id AND lines.company_id=posted.company_id
   AND lines.ledger_id=posted.ledger_id GROUP BY lines.company_id,lines.ledger_id,lines.account_id
 ) totals ON true
 JOIN companies company ON company.id=totals.company_id
 JOIN currencies currency ON currency.code=company.functional_currency
 GROUP BY totals.company_id,posted.ledger_id,totals.account_id,posted.period_id,company.functional_currency,currency.minor_units
 ON CONFLICT(company_id,ledger_id,account_id,fiscal_period_id,currency_id) DO UPDATE SET
  period_debit=account_balances.period_debit+EXCLUDED.period_debit,
  period_credit=account_balances.period_credit+EXCLUDED.period_credit,
  version=account_balances.version+1,updated_at=now();
 RETURN NULL;
END; $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_update_balances_on_posting ON account_moves;
CREATE TRIGGER trg_update_balances_on_posting AFTER UPDATE ON account_moves
 REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION update_account_balance_on_posting();

DO $$ DECLARE t text; BEGIN
  FOREACH t IN ARRAY ARRAY['company_ledgers','account_moves','account_move_lines','account_balances','posting_idempotency','financial_audit_logs','external_audit_checkpoints','year_end_closings','public_event_ingestions','public_event_account_mappings','ledger_journal_sequences'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('DROP POLICY IF EXISTS tenant_isolation_policy ON %I', t);
    IF t='public_event_account_mappings' THEN
      EXECUTE format('CREATE POLICY tenant_isolation_policy ON %I USING (company_id=app_current_company_id() AND (ledger_id=app_current_ledger_id() OR (ledger_id='''' AND app_current_ledger_id()=''primary''))) WITH CHECK (company_id=app_current_company_id() AND (ledger_id=app_current_ledger_id() OR (ledger_id='''' AND app_current_ledger_id()=''primary'')))', t);
    ELSE
      EXECUTE format('CREATE POLICY tenant_isolation_policy ON %I USING (company_id=app_current_company_id() AND ledger_id=app_current_ledger_id()) WITH CHECK (company_id=app_current_company_id() AND ledger_id=app_current_ledger_id())', t);
    END IF;
  END LOOP;
END $$;
-- Registry access is scoped by company and ledger, and only a trusted app
-- transaction can create a registry row.
DROP POLICY IF EXISTS tenant_isolation_policy ON company_ledgers;
CREATE POLICY tenant_isolation_policy ON company_ledgers USING(company_id=app_current_company_id() AND ledger_id=app_current_ledger_id()) WITH CHECK(company_id=app_current_company_id() AND ledger_id=app_current_ledger_id());
