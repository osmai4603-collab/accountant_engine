// Package postgresstore provides a PostgreSQL-backed IFRS 15 contract store.
package postgresstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_engine/modules/ifrs15"
)

var (
	ErrDatabaseRequired       = errors.New("PostgreSQL pool is required")
	ErrContractAlreadyDeleted = errors.New("IFRS 15 contract was deleted and cannot be replaced")
)

const contractTable = "ifrs15_revenue_contracts"

// ContractStore persists IFRS 15 contract snapshots in the project's tenant
// isolated PostgreSQL table. The caller owns the pool and schema migrations.
type ContractStore struct {
	pool *pgxpool.Pool
}

var _ ifrs15.ContractStore = (*ContractStore)(nil)

func New(pool *pgxpool.Pool) (*ContractStore, error) {
	if pool == nil {
		return nil, ErrDatabaseRequired
	}
	return &ContractStore{pool: pool}, nil
}

func (s *ContractStore) SaveContract(ctx context.Context, companyID uuid.UUID, contract ifrs15.Contract) error {
	if s == nil || s.pool == nil {
		return ErrDatabaseRequired
	}
	if companyID == uuid.Nil {
		return ifrs15.ErrStoreCompanyNil
	}
	if err := contract.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(contract)
	if err != nil {
		return fmt.Errorf("encode IFRS 15 contract: %w", err)
	}
	tx, err := s.beginTenantTx(ctx, companyID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		INSERT INTO `+contractTable+` (id, company_id, customer_id, currency, transaction_price, contract_data)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb)
		ON CONFLICT (company_id, id) DO UPDATE SET
			customer_id = EXCLUDED.customer_id,
			currency = EXCLUDED.currency,
			transaction_price = EXCLUDED.transaction_price,
			contract_data = EXCLUDED.contract_data,
			updated_at = NOW()
		WHERE `+contractTable+`.deleted_at IS NULL`,
		contract.ID, companyID, contract.CustomerID, contract.Currency,
		contract.TransactionPrice.Amount().String(), string(data),
	)
	if err != nil {
		return fmt.Errorf("save IFRS 15 contract: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrContractAlreadyDeleted
	}
	return tx.Commit(ctx)
}

func (s *ContractStore) GetContract(ctx context.Context, companyID, id uuid.UUID) (ifrs15.Contract, error) {
	if s == nil || s.pool == nil {
		return ifrs15.Contract{}, ErrDatabaseRequired
	}
	if companyID == uuid.Nil || id == uuid.Nil {
		return ifrs15.Contract{}, ifrs15.ErrStoreCompanyNil
	}
	tx, err := s.beginTenantTx(ctx, companyID)
	if err != nil {
		return ifrs15.Contract{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var data []byte
	err = tx.QueryRow(ctx, `SELECT contract_data FROM `+contractTable+`
		WHERE company_id = $1 AND id = $2 AND deleted_at IS NULL`, companyID, id).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return ifrs15.Contract{}, ifrs15.ErrContractNotFound
	}
	if err != nil {
		return ifrs15.Contract{}, fmt.Errorf("load IFRS 15 contract: %w", err)
	}
	contract, err := decodeContract(data, id)
	if err != nil {
		return ifrs15.Contract{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ifrs15.Contract{}, err
	}
	return contract, nil
}

func (s *ContractStore) ListContracts(ctx context.Context, companyID uuid.UUID) ([]ifrs15.Contract, error) {
	if s == nil || s.pool == nil {
		return nil, ErrDatabaseRequired
	}
	if companyID == uuid.Nil {
		return nil, ifrs15.ErrStoreCompanyNil
	}
	tx, err := s.beginTenantTx(ctx, companyID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT id, contract_data FROM `+contractTable+`
		WHERE company_id = $1 AND deleted_at IS NULL ORDER BY id`, companyID)
	if err != nil {
		return nil, fmt.Errorf("list IFRS 15 contracts: %w", err)
	}
	defer rows.Close()
	contracts := make([]ifrs15.Contract, 0)
	for rows.Next() {
		var id uuid.UUID
		var data []byte
		if err := rows.Scan(&id, &data); err != nil {
			return nil, fmt.Errorf("scan IFRS 15 contract: %w", err)
		}
		contract, err := decodeContract(data, id)
		if err != nil {
			return nil, err
		}
		contracts = append(contracts, contract)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate IFRS 15 contracts: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return contracts, nil
}

// DeleteContract writes a deletion timestamp. Contract evidence stays in the
// table for audit; its id cannot be reused after deletion.
func (s *ContractStore) DeleteContract(ctx context.Context, companyID, id uuid.UUID) error {
	if s == nil || s.pool == nil {
		return ErrDatabaseRequired
	}
	if companyID == uuid.Nil || id == uuid.Nil {
		return ifrs15.ErrStoreCompanyNil
	}
	tx, err := s.beginTenantTx(ctx, companyID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE `+contractTable+`
		SET deleted_at = NOW(), updated_at = NOW()
		WHERE company_id = $1 AND id = $2 AND deleted_at IS NULL`, companyID, id)
	if err != nil {
		return fmt.Errorf("delete IFRS 15 contract: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ifrs15.ErrContractNotFound
	}
	return tx.Commit(ctx)
}

func (s *ContractStore) beginTenantTx(ctx context.Context, companyID uuid.UUID) (pgx.Tx, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin IFRS 15 store transaction: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_company_id', $1, true)`, companyID.String()); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("set IFRS 15 tenant context: %w", err)
	}
	return tx, nil
}

func decodeContract(data []byte, expectedID uuid.UUID) (ifrs15.Contract, error) {
	var contract ifrs15.Contract
	if err := json.Unmarshal(data, &contract); err != nil {
		return ifrs15.Contract{}, fmt.Errorf("decode IFRS 15 contract: %w", err)
	}
	if contract.ID != expectedID {
		return ifrs15.Contract{}, fmt.Errorf("stored IFRS 15 contract ID mismatch: expected %s", expectedID)
	}
	if err := contract.Validate(); err != nil {
		return ifrs15.Contract{}, fmt.Errorf("validate stored IFRS 15 contract: %w", err)
	}
	return contract, nil
}
