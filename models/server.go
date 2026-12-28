package models

import (
	"time"

	"app/internal/i18n"
)

// Roles of a ServerProcess.
const (
	ServerWeb       = "web"
	ServerWorker    = "worker"
	ServerScheduler = "scheduler"
)

// ServerProcess is the last report of one process of the app (platform
// database). A restarted process takes over its predecessor's row.
type ServerProcess struct {
	ID int64 `json:"id"`
	// Identity is a hash of the host, role and queues.
	Identity string `json:"-"`
	// Instance tells a process from the one that had the row before it.
	Instance string `json:"-"`
	Host     string `json:"host"`
	Role     string `json:"role"`
	// Queues are the comma-separated queues a worker takes jobs from.
	Queues      string    `json:"queues"`
	Version     string    `json:"version"`
	StartedAt   time.Time `json:"started_at"`
	SeenAt      time.Time `json:"seen_at"`
	CPUPercent  int       `json:"cpu_percent"`
	MemoryUsed  int64     `json:"memory_used"`
	MemoryTotal int64     `json:"memory_total"`
	DiskUsed    int64     `json:"disk_used"`
	DiskTotal   int64     `json:"disk_total"`
	DBInUse     int       `json:"db_in_use"`
	DBMax       int       `json:"db_max"`
}

// ServerAlert is a problem the server monitor sees now. Its row goes away once
// the problem does.
type ServerAlert struct {
	ID        int64     `json:"id"`
	Key       string    `json:"-"`
	Problem   i18n.Text `json:"-"` // rendered per reader by the handler
	StartedAt time.Time `json:"started_at"`
	// NotifiedAt is empty until the problem has lasted long enough to report.
	NotifiedAt *time.Time `json:"notified_at"`
}
