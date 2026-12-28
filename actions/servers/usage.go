package servers

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"

	"go.laravel.com/config"
)

type usage struct {
	cpuPercent              int
	memoryUsed, memoryTotal int64
	diskUsed, diskTotal     int64
}

// readUsage reads what it can; a figure the system won't give stays zero.
func readUsage(ctx context.Context) usage {
	var u usage
	// Interval 0: the average since the last report.
	percents, cpuErr := cpu.PercentWithContext(ctx, 0, false)
	if len(percents) > 0 {
		u.cpuPercent = int(math.Round(percents[0]))
	}
	memory, memErr := mem.VirtualMemoryWithContext(ctx)
	if memErr == nil {
		u.memoryUsed, u.memoryTotal = containerMemory("/sys/fs/cgroup", int64(memory.Used), int64(memory.Total))
	}
	files, diskErr := disk.UsageWithContext(ctx, config.From(ctx).App.StoragePath())
	if diskErr == nil {
		// Free leaves out the blocks reserved for root, as df does.
		u.diskUsed, u.diskTotal = int64(files.Used), int64(files.Used+files.Free)
	}
	if err := errors.Join(cpuErr, memErr, diskErr); err != nil {
		slog.WarnContext(ctx, "Could not read all of the server's usage.", "error", err)
	}
	return u
}

// containerMemory is the memory of the container (cgroup v2, mounted at dir)
// when it has a limit of its own, else the host's.
func containerMemory(dir string, used, total int64) (int64, int64) {
	limit, ok := readNumber(dir + "/memory.max")
	if !ok || limit >= total {
		return used, total
	}
	current, ok := readNumber(dir + "/memory.current")
	if !ok {
		return used, total
	}
	// The kernel gives the file cache back when memory runs short.
	stat, _ := os.ReadFile(dir + "/memory.stat")
	for line := range strings.Lines(string(stat)) {
		if value, found := strings.CutPrefix(line, "inactive_file "); found {
			cache, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			current = max(current-cache, 0)
		}
	}
	return current, limit
}

// readNumber is false for a missing file and for "max", which means no limit.
func readNumber(path string) (int64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	return n, err == nil
}
