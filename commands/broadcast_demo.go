package commands

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/event"

	"app/events"
)

// BroadcastDemo dispatches the sample DemoPinged broadcast event.
type BroadcastDemo struct {
	message string
}

func (*BroadcastDemo) Name() string { return "broadcast:demo" }
func (*BroadcastDemo) Description() string {
	return "Dispatch the sample broadcast event (public channel demo)"
}

func (c *BroadcastDemo) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.message, "message", "hello from demo.pinged", "Payload message")
}

func (c *BroadcastDemo) Run(ctx context.Context, out *console.Console) error {
	message := strings.TrimSpace(c.message)
	if message == "" {
		message = "hello from demo.pinged"
	}

	if err := event.Dispatch(ctx, events.DemoPinged{Message: message}); err != nil {
		return err
	}

	out.Info(fmt.Sprintf("Broadcast demo.pinged on public channel \"demo\" (%s)", message))
	out.Line("With BROADCAST_CONNECTION=log (default), check the application log.")
	out.Line("For the browser: set BROADCAST_CONNECTION=reverb, run laravel reverb:start, and subscribe to channel \"demo\" for event \"demo.pinged\".")
	out.Line("See docs/realtime.md.")
	return nil
}
