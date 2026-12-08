package orders

import "testing"

func TestOrderStatusIsDerivedFromItems(t *testing.T) {
	mk := func(s ...string) []Item {
		out := make([]Item, len(s))
		for i, v := range s {
			out[i] = Item{Status: v}
		}
		return out
	}
	cases := []struct {
		name  string
		items []Item
		want  string
	}{
		{"all pending", mk("pending", "pending"), StatusPending},
		{"one started", mk("pending", "preparing"), StatusPreparing},
		{"one served one pending", mk("served", "pending"), StatusPreparing},
		{"all served", mk("served", "served"), StatusServed},
		{"cancelled items are ignored", mk("served", "cancelled"), StatusServed},
		{"all ready", mk("ready", "ready"), StatusReady},
		{"ready and served", mk("ready", "served"), StatusReady},
		{"ready next to pending", mk("ready", "pending"), StatusPreparing},
		{"only cancelled", mk("cancelled", "cancelled"), StatusCancelled},
		{"pending next to cancelled", mk("pending", "cancelled"), StatusPending},
		{"no items", nil, StatusCancelled},
	}
	for _, c := range cases {
		if got := orderStatus(c.items); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}
