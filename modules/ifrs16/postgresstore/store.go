// Package postgresstore provides a tenant-isolated PostgreSQL store for IFRS 16 lessee contracts.
package postgresstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accounting_engine/modules/ifrs16"
)

var ErrDatabaseRequired = errors.New("PostgreSQL pool is required")

const contractTable = "ifrs16_lease_contracts"

type ContractStore struct {
	pool *pgxpool.Pool
}

var _ ifrs16.LeaseContractStore = (*ContractStore)(nil)

func New(pool *pgxpool.Pool) (*ContractStore, error) {
	if pool == nil {
		return nil, ErrDatabaseRequired
	}
	return &ContractStore{pool: pool}, nil
}

func (s *ContractStore) SaveLeaseContract(ctx context.Context, companyID uuid.UUID, contract ifrs16.LeaseContract) error {
	if s == nil || s.pool == nil {
		return ErrDatabaseRequired
	}
	if companyID == uuid.Nil {
		return ifrs16.ErrLeaseCompanyRequired
	}
	contract.Reference = strings.TrimSpace(contract.Reference)
	if err := contract.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(contract)
	if err != nil {
		return fmt.Errorf("encode IFRS 16 lease contract: %w", err)
	}
	tx, err := s.beginTenantTx(ctx, companyID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		INSERT INTO `+contractTable+` (company_id, lease_reference, currency, commencement_date, lease_data)
		VALUES ($1, $2, $3, $4, $5::jsonb)
		ON CONFLICT (company_id, lease_reference) DO UPDATE SET
			currency = EXCLUDED.currency,
			commencement_date = EXCLUDED.commencement_date,
			lease_data = EXCLUDED.lease_data,
			updated_at = NOW()
		WHERE `+contractTable+`.deleted_at IS NULL`,
		companyID, strings.TrimSpace(contract.Reference), contract.Currency, contract.CommencementDate, string(data),
	)
	if err != nil {
		return fmt.Errorf("save IFRS 16 lease contract: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ifrs16.ErrLeaseContractAlreadyDeleted
	}
	return tx.Commit(ctx)
}

func (s *ContractStore) GetLeaseContract(ctx context.Context, companyID uuid.UUID, reference string) (ifrs16.LeaseContract, error) {
	if s == nil || s.pool == nil {
		return ifrs16.LeaseContract{}, ErrDatabaseRequired
	}
	if companyID == uuid.Nil {
		return ifrs16.LeaseContract{}, ifrs16.ErrLeaseCompanyRequired
	}
	if strings.TrimSpace(reference) == "" {
		return ifrs16.LeaseContract{}, ifrs16.ErrLeaseContractNotFound
	}
	tx, err := s.beginTenantTx(ctx, companyID)
	if err != nil {
		return ifrs16.LeaseContract{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var data []byte
	var currency string
	var commencementDate time.Time
	err = tx.QueryRow(ctx, `SELECT currency, commencement_date, lease_data FROM `+contractTable+`
		WHERE company_id = $1 AND lease_reference = $2 AND deleted_at IS NULL`,
		companyID, strings.TrimSpace(reference)).Scan(&currency, &commencementDate, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return ifrs16.LeaseContract{}, ifrs16.ErrLeaseContractNotFound
	}
	if err != nil {
		return ifrs16.LeaseContract{}, fmt.Errorf("load IFRS 16 lease contract: %w", err)
	}
	contract, err := decodeContract(data, reference, currency, commencementDate)
	if err != nil {
		return ifrs16.LeaseContract{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ifrs16.LeaseContract{}, err
	}
	return contract, nil
}

func (s *ContractStore) ListLeaseContracts(ctx context.Context, companyID uuid.UUID) ([]ifrs16.LeaseContract, error) {
	if s == nil || s.pool == nil {
		return nil, ErrDatabaseRequired
	}
	if companyID == uuid.Nil {
		return nil, ifrs16.ErrLeaseCompanyRequired
	}
	tx, err := s.beginTenantTx(ctx, companyID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT lease_reference, currency, commencement_date, lease_data FROM `+contractTable+`
		WHERE company_id = $1 AND deleted_at IS NULL ORDER BY lease_reference`, companyID)
	if err != nil {
		return nil, fmt.Errorf("list IFRS 16 lease contracts: %w", err)
	}
	defer rows.Close()
	contracts := make([]ifrs16.LeaseContract, 0)
	for rows.Next() {
		var reference string
		var currency string
		var commencementDate time.Time
		var data []byte
		if err := rows.Scan(&reference, &currency, &commencementDate, &data); err != nil {
			return nil, fmt.Errorf("scan IFRS 16 lease contract: %w", err)
		}
		contract, err := decodeContract(data, reference, currency, commencementDate)
		if err != nil {
			return nil, err
		}
		contracts = append(contracts, contract)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate IFRS 16 lease contracts: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return contracts, nil
}

func (s *ContractStore) DeleteLeaseContract(ctx context.Context, companyID uuid.UUID, reference string) error {
	if s == nil || s.pool == nil {
		return ErrDatabaseRequired
	}
	if companyID == uuid.Nil {
		return ifrs16.ErrLeaseCompanyRequired
	}
	if strings.TrimSpace(reference) == "" {
		return ifrs16.ErrLeaseContractNotFound
	}
	tx, err := s.beginTenantTx(ctx, companyID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE `+contractTable+`
		SET deleted_at = NOW(), updated_at = NOW()
		WHERE company_id = $1 AND lease_reference = $2 AND deleted_at IS NULL`,
		companyID, strings.TrimSpace(reference))
	if err != nil {
		return fmt.Errorf("delete IFRS 16 lease contract: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ifrs16.ErrLeaseContractNotFound
	}
	return tx.Commit(ctx)
}

func (s *ContractStore) beginTenantTx(ctx context.Context, companyID uuid.UUID) (pgx.Tx, error) {
	if ctx == nil {
		return nil, errors.New("IFRS 16 store context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin IFRS 16 lease store transaction: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_company_id', $1, true)`, companyID.String()); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("set IFRS 16 tenant context: %w", err)
	}
	return tx, nil
}

func decodeContract(data []byte, expectedReference, expectedCurrency string, expectedCommencementDate time.Time) (ifrs16.LeaseContract, error) {
	var contract ifrs16.LeaseContract
	if err := json.Unmarshal(data, &contract); err != nil {
		return ifrs16.LeaseContract{}, fmt.Errorf("decode IFRS 16 lease contract: %w", err)
	}
	if strings.TrimSpace(contract.Reference) != strings.TrimSpace(expectedReference) {
		return ifrs16.LeaseContract{}, fmt.Errorf("stored IFRS 16 lease reference mismatch: expected %q", expectedReference)
	}
	if contract.Currency != expectedCurrency || !contract.CommencementDate.Equal(expectedCommencementDate) {
		return ifrs16.LeaseContract{}, errors.New("stored IFRS 16 lease projection does not match its contract payload")
	}
	if err := contract.Validate(); err != nil {
		return ifrs16.LeaseContract{}, fmt.Errorf("validate stored IFRS 16 lease contract: %w", err)
	}
	return contract, nil
}
