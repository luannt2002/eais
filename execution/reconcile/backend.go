package reconcile

import (
	"context"
	"errors"
)

type VersionRow = versionRow

var ErrKeyRace = errKeyRace

func IsRelockError(err error) bool {
	var rl *relockError
	return errors.As(err, &rl)
}

type Txn interface {
	GetRecord(key string) (*Record, error)
	Lock(k int64) error
	VersionsOf(key string) ([]VersionRow, error)
	FindByFingerprint(fp string) (string, error)
	SlotRecords(entity, day string) ([]*Record, error)
	InsertRecord(r *Record) error
	UpdateRecord(r *Record) error
	InsertVersion(v VersionRow) error
	InsertHistory(h HistoryEntry) error
	InsertLedger(e DeliveryEntry) error
}

type Backend interface {
	RunTx(ctx context.Context, tenant string, fn func(tx Txn) (commit bool, err error)) error
	ReadRecord(ctx context.Context, tenant, key string) (Record, bool, error)
	ReadRecords(ctx context.Context, tenant string) ([]Record, error)
	ReadLedger(ctx context.Context, tenant, batchID string) ([]DeliveryEntry, error)
	ReadHistory(ctx context.Context, tenant, key string) ([]HistoryEntry, error)
}

type txnAdapter struct{ inner Txn }

func (a txnAdapter) getRecord(key string) (*Record, error)       { return a.inner.GetRecord(key) }
func (a txnAdapter) lock(k int64) error                          { return a.inner.Lock(k) }
func (a txnAdapter) versionsOf(key string) ([]versionRow, error) { return a.inner.VersionsOf(key) }
func (a txnAdapter) findByFingerprint(fp string) (string, error) {
	return a.inner.FindByFingerprint(fp)
}
func (a txnAdapter) slotRecords(e, d string) ([]*Record, error) { return a.inner.SlotRecords(e, d) }
func (a txnAdapter) insertRecord(r *Record) error               { return a.inner.InsertRecord(r) }
func (a txnAdapter) updateRecord(r *Record) error               { return a.inner.UpdateRecord(r) }
func (a txnAdapter) insertVersion(v versionRow) error           { return a.inner.InsertVersion(v) }
func (a txnAdapter) insertHistory(h HistoryEntry) error         { return a.inner.InsertHistory(h) }
func (a txnAdapter) insertLedger(e DeliveryEntry) error         { return a.inner.InsertLedger(e) }

type BackendStore struct {
	backend       Backend
	opt           Options
	afterSlotRead func()
}

func NewBackendStore(b Backend, opt Options) *BackendStore {
	return &BackendStore{backend: b, opt: opt}
}

var _ Store = (*BackendStore)(nil)

func (s *BackendStore) SetAfterSlotRead(f func()) { s.afterSlotRead = f }

func (s *BackendStore) setAfterSlotRead(f func()) { s.afterSlotRead = f }

func (s *BackendStore) run(ctx context.Context, fn func(c *opctx) error) error {
	tenant, err := tenantFrom(ctx)
	if err != nil {
		return err
	}
	return retryOp(func(want []lockRef) error {
		return s.backend.RunTx(ctx, tenant, func(tx Txn) (bool, error) {
			c := newOpctx(tenant, s.opt, txnAdapter{inner: tx})
			c.afterSlotRead = s.afterSlotRead
			err := c.ensureLocks(want)
			if err == nil {
				err = fn(c)
			}
			return c.close(err)
		})
	})
}

func (s *BackendStore) Deliver(ctx context.Context, batchID string, ordinal int, it Item) (DeliveryEntry, error) {
	var out DeliveryEntry
	err := s.run(ctx, func(c *opctx) error {
		e, err := c.deliver(batchID, ordinal, it)
		out = e
		return err
	})
	return out, err
}

func (s *BackendStore) DeliverBatch(ctx context.Context, items []Item) (Receipt, error) {
	return deliverBatch(ctx, s, items)
}

func (s *BackendStore) Decide(ctx context.Context, cmd Command) (Record, error) {
	var out Record
	err := s.run(ctx, func(c *opctx) error {
		r, err := c.decide(cmd)
		out = r
		return err
	})
	return out, err
}

func (s *BackendStore) Retract(ctx context.Context, key, actor, why string) error {
	return s.run(ctx, func(c *opctx) error { return c.retract(key, actor, why) })
}

func (s *BackendStore) Amend(ctx context.Context, key string, it Item, actor, why string) error {
	return s.run(ctx, func(c *opctx) error { return c.amend(key, it, actor, why) })
}

func (s *BackendStore) Record(ctx context.Context, key string) (Record, bool, error) {
	tenant, err := tenantFrom(ctx)
	if err != nil {
		return Record{}, false, err
	}
	return s.backend.ReadRecord(ctx, tenant, key)
}

func (s *BackendStore) Records(ctx context.Context) ([]Record, error) {
	tenant, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.backend.ReadRecords(ctx, tenant)
	sortRecords(out)
	return out, err
}

func (s *BackendStore) Ledger(ctx context.Context, batchID string) ([]DeliveryEntry, error) {
	tenant, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.backend.ReadLedger(ctx, tenant, batchID)
	sortLedger(out)
	return out, err
}

func (s *BackendStore) History(ctx context.Context, key string) ([]HistoryEntry, error) {
	tenant, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	return s.backend.ReadHistory(ctx, tenant, key)
}

func (s *BackendStore) Receipt(ctx context.Context, batchID string) (Receipt, error) {
	es, err := s.Ledger(ctx, batchID)
	return BuildReceipt(batchID, es), err
}

func (s *BackendStore) Totals(ctx context.Context) ([]Total, error) {
	rs, err := s.Records(ctx)
	if err != nil {
		return nil, err
	}
	return totalsOf(rs), nil
}
