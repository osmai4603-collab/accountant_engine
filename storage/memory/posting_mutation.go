package memory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
)

// PutOpenLineJSON stores the JSON representation used by the subledger row.
// It is an adapter hook for hosts that pair the memory posting store with a
// subledger repository; posting mutations still use compare-and-swap.
func (d *Driver) PutOpenLineJSON(ctx context.Context, companyID types.CompanyID, recordID uuid.UUID, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if companyID == (types.CompanyID{}) || recordID == uuid.Nil || !json.Valid(data) {
		return errors.New("memory: invalid open-line JSON")
	}
	if txDriver := transactionDriver(ctx, d); txDriver != d {
		return txDriver.PutOpenLineJSON(ctx, companyID, recordID, data)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.readOnly {
		return ErrReadOnlyTransaction
	}
	d.subledgerOpenLines[subledgerOpenLineKey{companyID: companyID, recordID: recordID}] = append(json.RawMessage(nil), data...)
	return nil
}

// GetOpenLineJSON returns the stored subledger row representation.
func (d *Driver) GetOpenLineJSON(ctx context.Context, companyID types.CompanyID, recordID uuid.UUID) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if txDriver := transactionDriver(ctx, d); txDriver != d {
		return txDriver.GetOpenLineJSON(ctx, companyID, recordID)
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	data, ok := d.subledgerOpenLines[subledgerOpenLineKey{companyID: companyID, recordID: recordID}]
	if !ok {
		return nil, errors.New("memory: open line not found")
	}
	return append([]byte(nil), data...), nil
}

// PutFixedAssetJSON stores the fixed-asset row representation used by typed
// posting mutations.
func (d *Driver) PutFixedAssetJSON(ctx context.Context, companyID types.CompanyID, recordID uuid.UUID, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if companyID == (types.CompanyID{}) || recordID == uuid.Nil || !json.Valid(data) {
		return errors.New("memory: invalid fixed-asset JSON")
	}
	if txDriver := transactionDriver(ctx, d); txDriver != d {
		return txDriver.PutFixedAssetJSON(ctx, companyID, recordID, data)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.readOnly {
		return ErrReadOnlyTransaction
	}
	d.fixedAssets[subledgerOpenLineKey{companyID: companyID, recordID: recordID}] = append(json.RawMessage(nil), data...)
	return nil
}

// GetFixedAssetJSON returns the fixed-asset row representation.
func (d *Driver) GetFixedAssetJSON(ctx context.Context, companyID types.CompanyID, recordID uuid.UUID) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if txDriver := transactionDriver(ctx, d); txDriver != d {
		return txDriver.GetFixedAssetJSON(ctx, companyID, recordID)
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	data, ok := d.fixedAssets[subledgerOpenLineKey{companyID: companyID, recordID: recordID}]
	if !ok {
		return nil, errors.New("memory: fixed asset not found")
	}
	return append([]byte(nil), data...), nil
}

func equalJSON(left, right []byte) bool {
	normalize := func(data []byte) ([]byte, error) {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			if err == nil {
				return nil, errors.New("memory: trailing JSON value")
			}
			return nil, err
		}
		return json.Marshal(value)
	}
	canonicalLeft, err := normalize(left)
	if err != nil {
		return false
	}
	canonicalRight, err := normalize(right)
	return err == nil && bytes.Equal(canonicalLeft, canonicalRight)
}
