package metrics

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"go.laravel.com/config"
	"go.laravel.com/redis"

	"app/internal/health"
)

// Redis figures come from the server's INFO, labelled by connection name, so
// they cover every command from every process without wrapping the client.
var (
	redisUp = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_up",
		Help: "1 when the Redis connection answers PING, 0 when it does not. Only connections the cache, session or queue use.",
	}, []string{"connection"})

	redisPing = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_ping_duration_seconds",
		Help: "Round-trip time of the last PING on a Redis connection.",
	}, []string{"connection"})

	redisCommands = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_commands_processed",
		Help: "Commands the Redis server has processed since it started (cumulative); use rate() for commands per second.",
	}, []string{"connection"})

	redisKeyspaceHits = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_keyspace_hits",
		Help: "Successful key lookups since the server started (cumulative).",
	}, []string{"connection"})

	redisKeyspaceMisses = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_keyspace_misses",
		Help: "Failed key lookups since the server started (cumulative).",
	}, []string{"connection"})

	redisRejectedConnections = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_rejected_connections",
		Help: "Connections the server refused since it started, usually because maxclients was reached (cumulative).",
	}, []string{"connection"})

	redisClients = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_connected_clients",
		Help: "Clients currently connected to the Redis server.",
	}, []string{"connection"})

	redisUsedMemory = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_used_memory_bytes",
		Help: "Memory the Redis server has allocated, in bytes.",
	}, []string{"connection"})

	redisMaxMemory = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_maxmemory_bytes",
		Help: "The Redis maxmemory limit in bytes; 0 when no limit is set.",
	}, []string{"connection"})
)

func refreshRedis(ctx context.Context) {
	cfg := config.From(ctx)
	for _, name := range health.RedisConnections(cfg) {
		client, err := redis.Manager(ctx).Client(name)
		if err != nil {
			redisUp.WithLabelValues(name).Set(0)
			continue
		}
		start := time.Now()
		if err := client.Ping(ctx).Err(); err != nil {
			redisUp.WithLabelValues(name).Set(0)
			slog.WarnContext(ctx, "Redis metrics ping failed.", "connection", name, "error", err)
			continue
		}
		redisUp.WithLabelValues(name).Set(1)
		redisPing.WithLabelValues(name).Set(time.Since(start).Seconds())

		raw, err := client.Info(ctx, "stats", "clients", "memory").Result()
		if err != nil {
			slog.WarnContext(ctx, "Redis metrics info failed.", "connection", name, "error", err)
			continue
		}
		setRedisInfo(name, parseRedisInfo(raw))
	}
}

func setRedisInfo(name string, info map[string]string) {
	redisCommands.WithLabelValues(name).Set(infoValue(info, "total_commands_processed"))
	redisKeyspaceHits.WithLabelValues(name).Set(infoValue(info, "keyspace_hits"))
	redisKeyspaceMisses.WithLabelValues(name).Set(infoValue(info, "keyspace_misses"))
	redisRejectedConnections.WithLabelValues(name).Set(infoValue(info, "rejected_connections"))
	redisClients.WithLabelValues(name).Set(infoValue(info, "connected_clients"))
	redisUsedMemory.WithLabelValues(name).Set(infoValue(info, "used_memory"))
	redisMaxMemory.WithLabelValues(name).Set(infoValue(info, "maxmemory"))
}

// parseRedisInfo reads INFO's "key:value" lines and skips the "# Section" headers.
func parseRedisInfo(raw string) map[string]string {
	info := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if key, value, ok := strings.Cut(line, ":"); ok {
			info[key] = value
		}
	}
	return info
}

func infoValue(info map[string]string, key string) float64 {
	v, _ := strconv.ParseFloat(info[key], 64)
	return v
}
