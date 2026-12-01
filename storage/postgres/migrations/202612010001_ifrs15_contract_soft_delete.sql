ALTER TABLE ifrs15_revenue_contracts
    ADD COLUMN IF NOT EXISTS deleted_at timestamptz;

CREATE INDEX IF NOT EXISTS idx_ifrs15_contracts_active_company
    ON ifrs15_revenue_contracts(company_id, id)
    WHERE deleted_at IS NULL;
