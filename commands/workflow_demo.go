package commands

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/workflow"

	"app/workflows"
)

// WorkflowDemo starts the sample DemoPing durable workflow.
type WorkflowDemo struct {
	message string
	seconds int
}

func (*WorkflowDemo) Name() string { return "workflow:demo" }
func (*WorkflowDemo) Description() string {
	return "Start the sample durable workflow (log → sleep → log)"
}

func (c *WorkflowDemo) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.message, "message", "hello from demo.ping", "Message carried through the run")
	flags.IntVar(&c.seconds, "seconds", 5, "How long the run sleeps between steps")
}

func (c *WorkflowDemo) Run(ctx context.Context, out *console.Console) error {
	message := strings.TrimSpace(c.message)
	if message == "" {
		message = "hello from demo.ping"
	}
	seconds := c.seconds
	if seconds <= 0 {
		seconds = 5
	}

	id, err := workflow.Start(ctx, workflows.DemoPing{
		Message:      message,
		SleepSeconds: seconds,
	})
	if err != nil {
		return err
	}

	out.Info(fmt.Sprintf("Started demo.ping run %s (sleep %ds)", id, seconds))
	out.Line("Keep a queue worker running (laravel queue:work), then:")
	out.Line(fmt.Sprintf("  laravel workflow:show %s", id))
	return nil
}
