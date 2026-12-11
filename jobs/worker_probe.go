package jobs

import (
	"context"
	"time"

	"app/internal/tenancy"
)

const workerProbeTTL = 10 * time.Minute

// WorkerProbe is dispatched by the platform's system check. Running it proves
// a queue worker took a job off the queue, not only that the queue answers.
type WorkerProbe struct {
	tenancy.PlatformJob
	Token string `json:"token"`
}

func (j WorkerProbe) Handle(ctx context.Context) error {
	return tenancy.SharedCache(ctx).Put(ctx, WorkerProbeKey(j.Token), true, workerProbeTTL)
}

// WorkerProbeKey is the cache key a WorkerProbe with token writes when it runs.
func WorkerProbeKey(token string) string {
	return "health:worker-probe:" + token
}
