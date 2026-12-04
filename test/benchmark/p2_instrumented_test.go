package benchmark

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/journal"
	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/types"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk"
	publicmasterdata "github.com/osmai4603-collab/accountant_engine/pkg/spi/masterdata"
	"github.com/osmai4603-collab/accountant_engine/storage/postgres"
	parity "github.com/osmai4603-collab/accountant_engine/test/contract_parity"
)

type p2SQLStat struct {
	SQL     string  `json:"sql"`
	Count   int64   `json:"count"`
	TotalMS float64 `json:"total_ms"`
	AvgMS   float64 `json:"avg_ms"`
}

type p2Measure struct {
	Name                     string       `json:"name"`
	Samples                  int          `json:"samples"`
	DurationMS               float64      `json:"duration_ms"`
	TPS                      float64      `json:"tps"`
	P50MS                    float64      `json:"p50_ms"`
	P95MS                    float64      `json:"p95_ms"`
	P99MS                    float64      `json:"p99_ms"`
	SQLRoundTrips            int64        `json:"sql_round_trips"`
	SQLTotalMS               float64      `json:"sql_total_ms"`
	RTPPerOp                 float64      `json:"round_trips_per_op"`
	SQLMSPerOp               float64      `json:"sql_ms_per_op"`
	TopSQL                   []p2SQLStat  `json:"top_sql"`
	LockSampleIntervalMS     int64        `json:"lock_sample_interval_ms"`
	LockSamples              int64        `json:"lock_samples"`
	LockSampleErrors         int64        `json:"lock_sample_errors"`
	LockWaitObservations     int64        `json:"lock_wait_observations"`
	MaxConcurrentLockWaiters int          `json:"max_concurrent_lock_waiters"`
	LockWaits                []p2LockWait `json:"lock_waits,omitempty"`
	Deadlocks                int64        `json:"deadlocks"`
	TempFiles                int64        `json:"temp_files"`
	TempBytes                int64        `json:"temp_bytes"`
	ExplainPlans             []string     `json:"explain_plans,omitempty"`
}

type p2LockWait struct {
	WaitEvent string `json:"wait_event"`
	Count     int64  `json:"count"`
	Query     string `json:"query"`
}

type p2DBStats struct{ Deadlocks, TempFiles, TempBytes int64 }

func newTracedPostgresBench(tb testing.TB, tracer *sqlTrace) *benchHarness {
	tb.Helper()
	ctx := context.Background()
	dsn := postgresDSN(tb)
	adminPool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		tb.Fatalf("connect: %v", err)
	}
	if err := adminPool.Ping(ctx); err != nil {
		adminPool.Close()
		tb.Fatalf("ping: %v", err)
	}
	schemaName := "bench_" + strings.ReplaceAll(uuid.NewString(), "-", "_")
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		adminPool.Close()
		tb.Fatalf("schema: %v", err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		adminPool.Close()
		tb.Fatalf("parse: %v", err)
	}
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = map[string]string{}
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	config.MaxConns = 32
	config.MinConns = 8
	config.MaxConnIdleTime = 5 * time.Minute
	config.MaxConnLifetime = 30 * time.Minute
	config.HealthCheckPeriod = time.Minute
	config.ConnConfig.Tracer = tracer
	testPool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		adminPool.Close()
		tb.Fatalf("pool: %v", err)
	}
	if err := postgres.EnsureSchema(ctx, testPool); err != nil {
		testPool.Close()
		adminPool.Close()
		tb.Fatalf("ensure: %v", err)
	}
	adapter := postgres.NewWithPool(testPool)
	fixture := parity.NewUnifiedFixture()
	fixture.Company.PresentationCurrency = "EUR"
	if err := parity.ProvisionFixture(ctx, adapter.MasterDataStore(), fixture); err != nil {
		testPool.Close()
		adminPool.Close()
		tb.Fatalf("fixture: %v", err)
	}
	ports := adapter.Ports()
	ports.Idempotency = payloadHashIdempotency{IdempotencyStore: ports.Idempotency}
	engine, err := sdk.NewBuilder(sdk.WithStoragePorts(ports)).Build(ctx)
	if err != nil {
		testPool.Close()
		adminPool.Close()
		tb.Fatalf("build: %v", err)
	}
	app, err := sdk.NewApplicationService(ports)
	if err != nil {
		_ = engine.Close()
		testPool.Close()
		adminPool.Close()
		tb.Fatalf("app: %v", err)
	}
	return &benchHarness{ports: ports, fixture: fixture, engine: engine, app: app, pool: testPool, cleanup: func() {
		_ = engine.Close()
		testPool.Close()
		_, _ = adminPool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		adminPool.Close()
	}}
}

func measurePosting(tb testing.TB, h *benchHarness, tracer *sqlTrace, workers, ops int, name string) p2Measure {
	return measurePostingWithFactory(tb, h, tracer, workers, ops, name, func(int) journal.JournalEntry {
		return h.newEntry(tb)
	})
}

func measurePostingWithFactory(
	tb testing.TB,
	h *benchHarness,
	tracer *sqlTrace,
	workers, ops int,
	name string,
	entryForWorker func(worker int) journal.JournalEntry,
) p2Measure {
	tb.Helper()
	var next atomic.Int64
	errCh := make(chan error, workers)
	latencies := make([]float64, 0, ops)
	var mu sync.Mutex
	start := time.Now()
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		worker := w
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := next.Add(1)
				if i > int64(ops) {
					return
				}
				t0 := time.Now()
				entry := entryForWorker(worker)
				if _, err := h.engine.Ledger().PostEntry(h.postCtx(), entry); err != nil {
					errCh <- err
					return
				}
				ms := float64(time.Since(t0).Microseconds()) / 1000
				mu.Lock()
				latencies = append(latencies, ms)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		tb.Fatalf("%s: %v", name, err)
	}
	dur := time.Since(start)
	sort.Float64s(latencies)
	count, total, by := tracer.snapshot()
	top := make([]p2SQLStat, 0, len(by))
	for sql, s := range by {
		top = append(top, p2SQLStat{SQL: compactSQL(sql), Count: s.Count, TotalMS: float64(s.Total.Microseconds()) / 1000, AvgMS: float64(s.Total.Microseconds()) / 1000 / float64(max1(s.Count))})
	}
	sort.Slice(top, func(i, j int) bool { return top[i].TotalMS > top[j].TotalMS })
	if len(top) > 15 {
		top = top[:15]
	}
	return p2Measure{Name: name, Samples: len(latencies), DurationMS: float64(dur.Milliseconds()), TPS: float64(len(latencies)) / dur.Seconds(), P50MS: percentile(latencies, .50), P95MS: percentile(latencies, .95), P99MS: percentile(latencies, .99), SQLRoundTrips: count, SQLTotalMS: float64(total.Microseconds()) / 1000, RTPPerOp: float64(count) / float64(max1(int64(len(latencies)))), SQLMSPerOp: float64(total.Microseconds()) / 1000 / float64(max1(int64(len(latencies)))), TopSQL: top}
}

// TestP2PostingAccountDistributionProfile holds the company, journal, posting
// volume and worker count constant while comparing shared accounts with
// per-worker account pairs. It is diagnostic only; it does not redefine the
// release workload or certify an SLO.
func TestP2PostingAccountDistributionProfile(t *testing.T) {
	if os.Getenv("POSTGRES_URL") == "" {
		t.Skip("requires POSTGRES_URL")
	}
	workers := envInt("POSTING_SLO_WORKERS", 16)
	ops := envInt("POSTING_SLO_OPS", 300)
	tracer := newSQLTrace()
	h := newTracedPostgresBench(t, tracer)
	defer h.cleanup()

	masterData := postgres.NewWithPool(h.pool).MasterDataStore()
	pairs := make([][2]types.AccountID, workers)
	for worker := range workers {
		cashID := types.NewAccountID()
		revenueID := types.NewAccountID()
		for _, account := range []publicmasterdata.Account{
			{ID: cashID, CompanyID: h.fixture.Company.ID, Code: fmt.Sprintf("P2C%03d", worker), Name: "P2 profile cash", Type: publicmasterdata.AccountTypeAsset, NormalBalance: publicmasterdata.NormalBalanceDebit, Currency: "USD", IsActive: true},
			{ID: revenueID, CompanyID: h.fixture.Company.ID, Code: fmt.Sprintf("P2R%03d", worker), Name: "P2 profile revenue", Type: publicmasterdata.AccountTypeIncome, NormalBalance: publicmasterdata.NormalBalanceCredit, Currency: "USD", IsActive: true},
		} {
			if err := masterData.CreateAccount(context.Background(), account); err != nil {
				t.Fatalf("create worker %d account %s: %v", worker, account.Code, err)
			}
		}
		pairs[worker] = [2]types.AccountID{cashID, revenueID}
	}

	for range 20 {
		h.post(t)
	}
	tracer.reset()
	shared := measurePostingWithFactory(t, h, tracer, workers, ops, "shared-accounts", func(int) journal.JournalEntry {
		return h.newEntry(t)
	})
	tracer.reset()
	distributed := measurePostingWithFactory(t, h, tracer, workers, ops, "per-worker-accounts", func(worker int) journal.JournalEntry {
		entry := h.newEntry(t)
		entry.Lines[0].AccountID = pairs[worker][0]
		entry.Lines[1].AccountID = pairs[worker][1]
		return entry
	})

	result := struct {
		PostgreSQL  string    `json:"postgresql_server_version"`
		Workers     int       `json:"workers"`
		Operations  int       `json:"operations_per_scenario"`
		Shared      p2Measure `json:"shared_accounts"`
		Distributed p2Measure `json:"per_worker_accounts"`
	}{Workers: workers, Operations: ops, Shared: shared, Distributed: distributed}
	if err := h.pool.QueryRow(context.Background(), `SHOW server_version`).Scan(&result.PostgreSQL); err != nil {
		t.Fatalf("read PostgreSQL version: %v", err)
	}
	payload, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatalf("encode account distribution result: %v", err)
	}
	t.Logf("P2_ACCOUNT_DISTRIBUTION=%s", string(payload))
	out := filepath.Join("..", "..", "docs", "evidence", "2026-11-30-remediation-resume", "posting_account_distribution_640157.json")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatalf("create account distribution evidence directory: %v", err)
	}
	if err := os.WriteFile(out, append(payload, '\n'), 0o644); err != nil {
		t.Fatalf("write account distribution evidence: %v", err)
	}
}

func max1(v int64) int64 {
	if v <= 0 {
		return 1
	}
	return v
}
func compactSQL(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 220 {
		return s[:220] + "..."
	}
	return s
}

func TestP2PostingSQLTrace(t *testing.T) {
	if os.Getenv("POSTGRES_URL") == "" {
		t.Skip("requires POSTGRES_URL")
	}
	tracer := newSQLTrace()
	h := newTracedPostgresBench(t, tracer)
	defer h.cleanup()
	for i := 0; i < 20; i++ {
		e := h.newEntry(t)
		if _, err := h.engine.Ledger().PostEntry(h.postCtx(), e); err != nil {
			t.Fatalf("warmup: %v", err)
		}
	}
	tracer.reset()
	adminPool, err := pgxpool.New(context.Background(), postgresDSN(t))
	if err != nil {
		t.Fatalf("create statistics pool: %v", err)
	}
	defer adminPool.Close()
	beforeStats := readP2DBStats(t, adminPool)
	samplerCtx, stopSampler := context.WithCancel(context.Background())
	samples := make(chan p2LockWait, 10000)
	var lockSampleCount, lockObservations atomic.Int64
	var lockSampleErrors atomic.Int64
	var maxWaiters atomic.Int64
	samplerDone := make(chan struct{})
	go func() {
		defer close(samplerDone)
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-samplerCtx.Done():
				return
			case <-ticker.C:
				lockSampleCount.Add(1)
				rows, err := adminPool.Query(samplerCtx, `SELECT wait_event, left(query,160)
					FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND pid<>pg_backend_pid()`)
				if err != nil {
					lockSampleErrors.Add(1)
					continue
				}
				var active int64
				for rows.Next() {
					var wait, query string
					if rows.Scan(&wait, &query) != nil {
						continue
					}
					active++
					lockObservations.Add(1)
					select {
					case samples <- p2LockWait{WaitEvent: wait, Count: 1, Query: query}:
					default:
					}
				}
				rows.Close()
				for old := maxWaiters.Load(); active > old && !maxWaiters.CompareAndSwap(old, active); old = maxWaiters.Load() {
				}
			}
		}
	}()
	m := measurePosting(t, h, tracer, envInt("POSTING_SLO_WORKERS", 16), envInt("POSTING_SLO_OPS", 300), "current-traced")
	stopSampler()
	<-samplerDone
	close(samples)
	waitCounts := map[string]p2LockWait{}
	for sample := range samples {
		key := sample.WaitEvent + "\x00" + sample.Query
		item := waitCounts[key]
		item.WaitEvent, item.Query = sample.WaitEvent, sample.Query
		item.Count++
		waitCounts[key] = item
	}
	for _, item := range waitCounts {
		m.LockWaits = append(m.LockWaits, item)
	}
	sort.Slice(m.LockWaits, func(i, j int) bool { return m.LockWaits[i].Count > m.LockWaits[j].Count })
	m.LockSampleIntervalMS = 10
	m.LockSamples = lockSampleCount.Load()
	m.LockSampleErrors = lockSampleErrors.Load()
	m.LockWaitObservations = lockObservations.Load()
	m.MaxConcurrentLockWaiters = int(maxWaiters.Load())
	afterStats := readP2DBStats(t, adminPool)
	m.Deadlocks = afterStats.Deadlocks - beforeStats.Deadlocks
	m.TempFiles = afterStats.TempFiles - beforeStats.TempFiles
	m.TempBytes = afterStats.TempBytes - beforeStats.TempBytes
	m.ExplainPlans = collectPostingExplain(t, h.pool, uuid.UUID(h.fixture.Company.ID))

	b, _ := json.MarshalIndent(m, "", "  ")
	t.Logf("P2_TRACE=%s", string(b))
	out := filepath.Join("..", "..", "docs", "evidence", "2026-12-01-p2", "posting_sql_trace_current.json")
	_ = os.MkdirAll(filepath.Dir(out), 0o755)
	_ = os.WriteFile(out, b, 0o644)
}

func readP2DBStats(t *testing.T, pool *pgxpool.Pool) p2DBStats {
	t.Helper()
	var s p2DBStats
	if err := pool.QueryRow(context.Background(), `SELECT deadlocks,temp_files,temp_bytes FROM pg_stat_database WHERE datname=current_database()`).Scan(&s.Deadlocks, &s.TempFiles, &s.TempBytes); err != nil {
		t.Fatalf("read PostgreSQL database statistics: %v", err)
	}
	return s
}

func collectPostingExplain(t *testing.T, pool *pgxpool.Pool, companyID uuid.UUID) []string {
	t.Helper()
	queries := []string{
		`EXPLAIN (ANALYZE,BUFFERS) SELECT entry FROM account_moves WHERE company_id=$1 AND ledger_id='primary' AND id=(SELECT id FROM account_moves WHERE company_id=$1 AND ledger_id='primary' AND status IN ('posted','reversed') ORDER BY created_at DESC LIMIT 1)`,
		`EXPLAIN (ANALYZE,BUFFERS) SELECT status,entry_id FROM posting_idempotency WHERE company_id=$1 AND ledger_id='primary' AND idempotency_key='p2-trace-plan'`,
	}
	var plans []string
	for _, query := range queries {
		rows, err := pool.Query(context.Background(), query, companyID)
		if err != nil {
			t.Fatalf("EXPLAIN posting query: %v", err)
		}
		var lines []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			lines = append(lines, line)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rows.Close()
		plans = append(plans, strings.Join(lines, "\n"))
	}
	return plans
}
