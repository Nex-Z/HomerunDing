package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Publish immutable JSON so slow cloud calls never stall readers.
type updates struct {
	mu      sync.Mutex
	data    []byte
	changed chan struct{}
}

// Caller holds mu, or is initializing the app before serving requests.
func (a *app) panelState() map[string]any {
	return map[string]any{
		"connected": a.token != "",
		"snapshot":  a.snapshot,
		"problem":   a.problem,
		"nextSMS":   a.nextSMS,
	}
}

func (a *app) publish() {
	b, err := json.Marshal(a.panelState())
	if err != nil {
		return
	}
	u := &a.updates
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.changed != nil {
		close(u.changed)
	}
	u.changed = make(chan struct{})
	u.data = b
}
func (u *updates) current() ([]byte, <-chan struct{}) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.data, u.changed
}
func (a *app) stream(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" || r.Header.Get("Accept") != "text/event-stream" {
		http.Error(w, "invalid stream", 400)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		data, ch := a.updates.current()
		if _, e := fmt.Fprintf(w, "data: %s\n\n", data); e != nil {
			return
		}
		if http.NewResponseController(w).Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ch:
		case <-tick.C:
		}
	}
}
