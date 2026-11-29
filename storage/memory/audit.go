package memory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	publicgovernance "github.com/osmai4603-collab/accounting_engine/pkg/api/v1/governance"
	"github.com/osmai4603-collab/accounting_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/storage"
)

func (d *Driver) AppendAudit(ctx context.Context, record storage.AuditRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.readOnly {
		return ErrReadOnlyTransaction
	}
	d.appendAuditInternal(record)
	return nil
}

func (d *Driver) appendAuditInternal(record storage.AuditRecord) {
	// Chain hashes: SHA-256 of previousHash + record payload
	hasher := sha256.New()
	hasher.Write([]byte(d.auditLastHash))
	hasher.Write([]byte(record.CompanyID.String()))
	hasher.Write([]byte(record.EntityType))
	hasher.Write([]byte(record.EntityID))
	hasher.Write([]byte(record.Action))
	hasher.Write([]byte(record.ActorID))
	hasher.Write(record.Payload)
	d.auditLastHash = hex.EncodeToString(hasher.Sum(nil))

	d.auditRecords = append(d.auditRecords, record)
}

// GetAuditRecords returns a copy of stored audit records for testing.
func (d *Driver) GetAuditRecords() []storage.AuditRecord {
	d.mu.RLock()
	defer d.mu.RUnlock()
	res := make([]storage.AuditRecord, len(d.auditRecords))
	copy(res, d.auditRecords)
	return res
}

func cloneAuditLog(log publicgovernance.AuditLog) publicgovernance.AuditLog {
	cloned := log
	cloned.Payload = append([]byte(nil), log.Payload...)
	return cloned
}

func (d *Driver) AppendAuditLogAtomic(ctx context.Context, log publicgovernance.AuditLog) (publicgovernance.AuditLog, error) {
	if err := ctx.Err(); err != nil {
		return publicgovernance.AuditLog{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.appendAuditLogAtomicLocked(log, activeLedgerID(ctx))
}

// appendAuditLogAtomicLocked is the lock-holding core used both by the public
// port and by the posting commit path, which already owns d.mu.
func (d *Driver) appendAuditLogAtomicLocked(log publicgovernance.AuditLog, ledgerID string) (publicgovernance.AuditLog, error) {
	if d.readOnly {
		return publicgovernance.AuditLog{}, ErrReadOnlyTransaction
	}
	key := ledgerStateKey{companyID: log.CompanyID, ledgerID: ledgerID}
	logs := d.governanceAuditLogs[key]
	log.ID = int64(len(logs) + 1)
	log.SequenceNumber = uint64(len(logs) + 1)
	log.PreviousLogHash = publicgovernance.GenesisHash
	if len(logs) > 0 {
		log.PreviousLogHash = logs[len(logs)-1].CurrentLogHash
	}
	if log.Timestamp.IsZero() {
		log.Timestamp = time.Now().UTC()
	} else {
		log.Timestamp = log.Timestamp.UTC()
	}
	log.CurrentLogHash = publicgovernance.CalculateHash(log)
	stored := cloneAuditLog(log)
	d.governanceAuditLogs[key] = append(logs, stored)
	return cloneAuditLog(stored), nil
}

func (d *Driver) AppendAuditLog(ctx context.Context, log publicgovernance.AuditLog) error {
	_, err := d.AppendAuditLogAtomic(ctx, log)
	return err
}

func (d *Driver) GetLastAuditLogForCompany(ctx context.Context, companyID types.CompanyID) (*publicgovernance.AuditLog, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	logs := d.governanceAuditLogs[ledgerStateKey{companyID: companyID, ledgerID: activeLedgerID(ctx)}]
	if len(logs) == 0 {
		return nil, nil
	}
	last := cloneAuditLog(logs[len(logs)-1])
	return &last, nil
}

func (d *Driver) IterateAuditLogs(ctx context.Context, companyID types.CompanyID, fn func(publicgovernance.AuditLog) error) error {
	if fn == nil {
		return publicgovernance.ErrInvalidAuditSnapshot
	}
	d.mu.RLock()
	logs := d.cloneAuditLogsLocked(companyID, activeLedgerID(ctx))
	d.mu.RUnlock()
	for _, log := range logs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := fn(log); err != nil {
			return err
		}
	}
	return nil
}

func (d *Driver) cloneAuditLogsLocked(companyID types.CompanyID, ledgerID string) []publicgovernance.AuditLog {
	stored := d.governanceAuditLogs[ledgerStateKey{companyID: companyID, ledgerID: ledgerID}]
	cloned := make([]publicgovernance.AuditLog, len(stored))
	for i, log := range stored {
		cloned[i] = cloneAuditLog(log)
	}
	return cloned
}

func (d *Driver) GetAuditVerificationSnapshot(ctx context.Context, companyID types.CompanyID) (publicgovernance.AuditVerificationSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return publicgovernance.AuditVerificationSnapshot{}, err
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	ledgerID := activeLedgerID(ctx)
	logs := d.cloneAuditLogsLocked(companyID, ledgerID)
	key := ledgerStateKey{companyID: companyID, ledgerID: ledgerID}
	checkpoint, ok := d.governanceCheckpoints[key]
	if !ok {
		checkpoint = publicgovernance.AuditCheckpoint{
			CompanyID:      companyID,
			SequenceNumber: 0,
			Version:        0,
			LogHash:        publicgovernance.GenesisHash,
		}
	}
	return publicgovernance.AuditVerificationSnapshot{
		CompanyID:         companyID,
		SnapshotSequence:  uint64(len(logs)),
		Checkpoint:        checkpoint,
		CheckpointPresent: ok,
		Logs:              logs,
	}, nil
}

func (d *Driver) SetExternalAuditCheckpoint(ctx context.Context, companyID types.CompanyID, checkpoint publicgovernance.AuditCheckpoint) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.readOnly {
		return ErrReadOnlyTransaction
	}
	checkpoint.CompanyID = companyID
	if err := publicgovernance.ValidateCheckpoint(checkpoint); err != nil {
		return err
	}
	key := ledgerStateKey{companyID: companyID, ledgerID: activeLedgerID(ctx)}
	if current, ok := d.governanceCheckpoints[key]; ok &&
		(checkpoint.Version <= current.Version || checkpoint.SequenceNumber < current.SequenceNumber) {
		return publicgovernance.ErrInvalidAuditCheckpoint
	}
	d.governanceCheckpoints[key] = checkpoint
	return nil
}
