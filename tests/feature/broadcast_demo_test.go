package feature_test

import (
	"testing"

	"go.laravel.com/broadcast"
	"go.laravel.com/broadcasttest"
	"go.laravel.com/event"

	"app/events"
	"app/tests"
)

func TestDemoPingedBroadcastsOnPublicDemo(t *testing.T) {
	client := tests.New(t)
	fakes := broadcasttest.New(client)

	if err := event.Dispatch(client.Context(), events.DemoPinged{Message: "ping"}); err != nil {
		t.Fatal(err)
	}

	fakes.AssertBroadcasted(func(e events.DemoPinged, b broadcasttest.Broadcast) bool {
		if e.Message != "ping" {
			return false
		}
		if len(b.Channels) != 1 || b.Channels[0] != broadcast.Public("demo") {
			return false
		}
		payload := b.Payload()
		return payload["message"] == "ping"
	})
}

func TestBroadcastDemoCommand(t *testing.T) {
	client := tests.New(t)
	fakes := broadcasttest.New(client)

	client.Command("broadcast:demo --message=from-cli").AssertSuccessful()

	fakes.AssertBroadcasted(func(e events.DemoPinged, b broadcasttest.Broadcast) bool {
		return e.Message == "from-cli" &&
			len(b.Channels) == 1 &&
			b.Channels[0] == broadcast.Public("demo")
	})
}
