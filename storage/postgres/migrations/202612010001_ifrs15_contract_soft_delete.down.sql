DROP INDEX IF EXISTS idx_ifrs15_contracts_active_company;

ALTER TABLE ifrs15_revenue_contracts
    DROP COLUMN IF EXISTS deleted_at;
