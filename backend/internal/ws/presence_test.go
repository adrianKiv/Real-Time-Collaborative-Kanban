package ws

import (
	"encoding/json"
	"testing"
)

// drainPresence reads the PRESENCE events queued for a client and returns the
// user ids of the last one, so tests can assert on the newest snapshot.
func drainPresence(t *testing.T, c *Client) []uint {
	t.Helper()

	var last []uint
	for {
		select {
		case raw := <-c.send:
			var evt Event
			if err := json.Unmarshal(raw, &evt); err != nil {
				t.Fatalf("unmarshal event: %v", err)
			}
			if evt.Event != EventPresence {
				t.Fatalf("event = %q, want %q", evt.Event, EventPresence)
			}
			payload := evt.Payload.(map[string]any)
			last = nil
			for _, id := range payload["user_ids"].([]any) {
				last = append(last, uint(id.(float64)))
			}
		default:
			return last
		}
	}
}

func TestPresenceListsDistinctUsersAndBroadcasts(t *testing.T) {
	hub := NewHub()
	alice := NewClient(hub, nil, 1, 7)
	aliceTab := NewClient(hub, nil, 1, 7) // same user, second tab
	bob := NewClient(hub, nil, 1, 9)
	other := NewClient(hub, nil, 2, 11)

	hub.Join(alice)
	hub.Join(aliceTab)
	hub.Join(bob)
	hub.Join(other)

	got := drainPresence(t, alice)
	if len(got) != 2 || got[0] != 7 || got[1] != 9 {
		t.Fatalf("presence = %v, want [7 9]", got)
	}
	if n := hub.RoomSize(1); n != 3 {
		t.Fatalf("room size = %d, want 3 connections", n)
	}

	hub.Leave(bob)
	got = drainPresence(t, alice)
	if len(got) != 1 || got[0] != 7 {
		t.Fatalf("presence after leave = %v, want [7]", got)
	}

	// Leaving twice must not emit another event.
	hub.Leave(bob)
	if got := drainPresence(t, alice); got != nil {
		t.Fatalf("second leave broadcast %v, want nothing", got)
	}

	hub.Leave(alice)
	hub.Leave(aliceTab)
	if n := hub.RoomSize(1); n != 0 {
		t.Fatalf("room size = %d, want empty room", n)
	}
}
