// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type sseEvent struct {
	name string
	data string
}

type sseHub struct {
	mu   sync.RWMutex
	subs map[chan sseEvent]struct{}
}

func newSSEHub() *sseHub { return &sseHub{subs: map[chan sseEvent]struct{}{}} }

func (h *sseHub) publish(name string, v any) {
	// Zero allocation / zero JSON marshaling when no SSE subscribers are connected.
	h.mu.RLock()
	hasSubs := len(h.subs) > 0
	h.mu.RUnlock()
	if !hasSubs {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	msg := sseEvent{name, string(b)}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs {
		select {
		case ch <- msg:
		default:
		}
	}
}

func (s *Server) broadcast(name string, v any) { s.hub.publish(name, v) }

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "SSE not supported"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	ch := make(chan sseEvent, 128)
	s.hub.mu.Lock()
	s.hub.subs[ch] = struct{}{}
	s.hub.mu.Unlock()
	defer func() {
		s.hub.mu.Lock()
		delete(s.hub.subs, ch)
		s.hub.mu.Unlock()
	}()
	_, _ = fmt.Fprint(w, ": connected\n\n")
	fl.Flush()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			_, _ = fmt.Fprint(w, ": keepalive\n\n")
			fl.Flush()
		case ev := <-ch:
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.name, ev.data)
			fl.Flush()
		}
	}
}
