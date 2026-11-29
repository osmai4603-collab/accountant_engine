package benchmark

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
)

type sqlTrace struct {
	mu      sync.Mutex
	count   atomic.Int64
	totalNS atomic.Int64
	bySQL   map[string]*sqlStat
}

type sqlStat struct {
	Count int64
	Total time.Duration
}

type sqlTraceCtxKey struct{}

type sqlTraceStart struct {
	sql   string
	start time.Time
}

func newSQLTrace() *sqlTrace { return &sqlTrace{bySQL: map[string]*sqlStat{}} }

func (t *sqlTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, sqlTraceCtxKey{}, sqlTraceStart{sql: data.SQL, start: time.Now()})
}

func (t *sqlTrace) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	v, ok := ctx.Value(sqlTraceCtxKey{}).(sqlTraceStart)
	if !ok {
		return
	}
	d := time.Since(v.start)
	t.count.Add(1)
	t.totalNS.Add(d.Nanoseconds())
	t.mu.Lock()
	s := t.bySQL[v.sql]
	if s == nil {
		s = &sqlStat{}
		t.bySQL[v.sql] = s
	}
	s.Count++
	s.Total += d
	t.mu.Unlock()
}

func (t *sqlTrace) TraceBatchStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchStartData) context.Context {
	// count batch as 1 round trip; also record queued query count separately via SQL label
	_ = data
	return context.WithValue(ctx, sqlTraceCtxKey{}, sqlTraceStart{sql: "__batch__", start: time.Now()})
}

func (t *sqlTrace) TraceBatchQuery(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchQueryData) {
	// individual queued statements execute on server; count them as logical SQL ops but not extra round trips.
	d := time.Duration(0)
	_ = d
	t.mu.Lock()
	s := t.bySQL[data.SQL]
	if s == nil {
		s = &sqlStat{}
		t.bySQL[data.SQL] = s
	}
	s.Count++
	t.mu.Unlock()
}

func (t *sqlTrace) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchEndData) {
	v, ok := ctx.Value(sqlTraceCtxKey{}).(sqlTraceStart)
	if !ok {
		return
	}
	d := time.Since(v.start)
	t.count.Add(1)
	t.totalNS.Add(d.Nanoseconds())
	t.mu.Lock()
	s := t.bySQL[v.sql]
	if s == nil {
		s = &sqlStat{}
		t.bySQL[v.sql] = s
	}
	s.Count++
	s.Total += d
	t.mu.Unlock()
}

func (t *sqlTrace) snapshot() (count int64, total time.Duration, by map[string]sqlStat) {
	count = t.count.Load()
	total = time.Duration(t.totalNS.Load())
	by = make(map[string]sqlStat, len(t.bySQL))
	t.mu.Lock()
	for k, v := range t.bySQL {
		by[k] = *v
	}
	t.mu.Unlock()
	return
}

func (t *sqlTrace) reset() {
	t.mu.Lock()
	t.bySQL = map[string]*sqlStat{}
	t.count.Store(0)
	t.totalNS.Store(0)
	t.mu.Unlock()
}
