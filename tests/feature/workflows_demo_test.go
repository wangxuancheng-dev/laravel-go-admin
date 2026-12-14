package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/workflowtest"

	"app/tests"
	"app/workflows"
)

func TestDemoPingSleepsThenCompletes(t *testing.T) {
	t.Parallel()
	client := tests.New(t)

	run := workflowtest.Start(client, workflows.DemoPing{
		Message:      "ping",
		SleepSeconds: 5,
	})

	run.AssertStepRan("record start").
		AssertStepNotRan("record finish").
		AssertSleeping()

	client.Travel(5 * time.Second)
	run.Advance()

	run.AssertStepRan("record finish").
		AssertCompletedWith("ping")
}

func TestDemoPingDefaultsSleepWhenSecondsNonPositive(t *testing.T) {
	t.Parallel()
	client := tests.New(t)

	run := workflowtest.Start(client, workflows.DemoPing{
		Message:      "default-sleep",
		SleepSeconds: 0,
	})

	run.AssertSleeping()

	client.Travel(5 * time.Second)
	run.Advance()

	run.AssertCompletedWith("default-sleep")
}
