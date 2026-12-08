package events

import "go.laravel.com/broadcast"

// DemoPinged is the smallest broadcast sample: one public channel, one message.
// Run `laravel broadcast:demo` (default BROADCAST_CONNECTION=log writes to the
// app log). Switch to reverb + Echo to see it in the browser.
type DemoPinged struct {
	Message string `json:"message"`
}

func (DemoPinged) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{broadcast.Public("demo")}
}

func (DemoPinged) BroadcastAs() string { return "demo.pinged" }

// BroadcastNow publishes during Dispatch so the CLI sample needs no queue worker.
func (DemoPinged) BroadcastNow() bool { return true }
