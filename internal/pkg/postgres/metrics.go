package postgres

import (
	"fmt"
	"io"

	"github.com/JLugagne/capsilo/internal/pkg/metrics"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RegisterPoolMetrics registers Prometheus gauges and counters for pool stats
// labeled by poolName on reg.
func RegisterPoolMetrics(reg *metrics.Registry, poolName string, pool *pgxpool.Pool) {
	if reg == nil || pool == nil {
		return
	}
	label := metrics.EscapeLabel(poolName)
	reg.RegisterCollector(func(w io.Writer) {
		stat := pool.Stat()
		_, _ = fmt.Fprintf(w, "# HELP capsilo_pg_pool_acquired_conns Number of currently acquired connections in the pool.\n")
		_, _ = fmt.Fprintf(w, "# TYPE capsilo_pg_pool_acquired_conns gauge\n")
		_, _ = fmt.Fprintf(w, "capsilo_pg_pool_acquired_conns{pool=\"%s\"} %d\n", label, stat.AcquiredConns())

		_, _ = fmt.Fprintf(w, "# HELP capsilo_pg_pool_idle_conns Number of currently idle connections in the pool.\n")
		_, _ = fmt.Fprintf(w, "# TYPE capsilo_pg_pool_idle_conns gauge\n")
		_, _ = fmt.Fprintf(w, "capsilo_pg_pool_idle_conns{pool=\"%s\"} %d\n", label, stat.IdleConns())

		_, _ = fmt.Fprintf(w, "# HELP capsilo_pg_pool_total_conns Total number of connections in the pool.\n")
		_, _ = fmt.Fprintf(w, "# TYPE capsilo_pg_pool_total_conns gauge\n")
		_, _ = fmt.Fprintf(w, "capsilo_pg_pool_total_conns{pool=\"%s\"} %d\n", label, stat.TotalConns())

		_, _ = fmt.Fprintf(w, "# HELP capsilo_pg_pool_max_conns Maximum size of the pool.\n")
		_, _ = fmt.Fprintf(w, "# TYPE capsilo_pg_pool_max_conns gauge\n")
		_, _ = fmt.Fprintf(w, "capsilo_pg_pool_max_conns{pool=\"%s\"} %d\n", label, stat.MaxConns())

		_, _ = fmt.Fprintf(w, "# HELP capsilo_pg_pool_acquire_count_total Total number of successful connection acquires from the pool.\n")
		_, _ = fmt.Fprintf(w, "# TYPE capsilo_pg_pool_acquire_count_total counter\n")
		_, _ = fmt.Fprintf(w, "capsilo_pg_pool_acquire_count_total{pool=\"%s\"} %d\n", label, stat.AcquireCount())
	})
}
