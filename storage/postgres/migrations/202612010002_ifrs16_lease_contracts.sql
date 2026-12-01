CREATE TABLE IF NOT EXISTS ifrs16_lease_contracts (
    company_id uuid NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    lease_reference text NOT NULL,
    currency varchar(3) NOT NULL REFERENCES currencies(code) ON DELETE RESTRICT,
    commencement_date date NOT NULL,
    lease_data jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT NOW(),
    updated_at timestamptz NOT NULL DEFAULT NOW(),
    deleted_at timestamptz,
    PRIMARY KEY (company_id, lease_reference)
);

CREATE INDEX IF NOT EXISTS idx_ifrs16_lease_contracts_active_company
    ON ifrs16_lease_contracts(company_id, lease_reference)
    WHERE deleted_at IS NULL;

ALTER TABLE ifrs16_lease_contracts ENABLE ROW LEVEL SECURITY;
ALTER TABLE ifrs16_lease_contracts FORCE ROW LEVEL SECURITY;

CREATE POLICY ifrs16_lease_contracts_tenant_isolation ON ifrs16_lease_contracts
    FOR ALL
    USING (company_id = NULLIF(current_setting('app.current_company_id', true), '')::uuid)
    WITH CHECK (company_id = NULLIF(current_setting('app.current_company_id', true), '')::uuid);
