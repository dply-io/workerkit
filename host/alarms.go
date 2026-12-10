package host

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Durable Object alarms. workerd keeps alarms in the object's storage and runs overdue
// ones when it starts, but a sleeping worker has no process to notice one is due. The
// generated wrapper (workerd.WrapperJS) reports every setAlarm/deleteAlarm/alarm() here;
// the host keeps the times per worker (persisted next to the object storage) and wakes
// the worker when one is due.

func (h *Host) alarmFile(w *Worker) string { return filepath.Join(w.DataDir, "alarms.json") }

func (h *Host) loadAlarms(w *Worker) {
	w.alarms = map[string]int64{}
	if b, err := os.ReadFile(h.alarmFile(w)); err == nil {
		json.Unmarshal(b, &w.alarms)
	}
}

// saveAlarms writes atomically. Caller holds h.alarmMu.
func (h *Host) saveAlarms(w *Worker) {
	b, _ := json.Marshal(w.alarms)
	if err := os.MkdirAll(w.DataDir, 0o700); err != nil {
		log.Printf("alarms %s: %v", w.Name, err)
		return
	}
	tmp := h.alarmFile(w) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		os.Rename(tmp, h.alarmFile(w))
	}
}

// AlarmsHandler is the gateway service the wrapper calls: POST /set {id, time|null}.
// X-Worker-Name is injected by workerd; the token's tenant must own that worker.
func (h *Host) AlarmsHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		h.mu.Lock()
		w := h.workers[r.Header.Get("X-Worker-Name")]
		h.mu.Unlock()
		if !ok || w == nil || w.Tenant != tenant || r.Method != "POST" || r.URL.Path != "/set" {
			http.Error(rw, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			ID   string `json:"id"`
			Time *int64 `json:"time"`
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		if json.Unmarshal(b, &req) != nil || req.ID == "" {
			http.Error(rw, "bad request", http.StatusBadRequest)
			return
		}
		h.alarmMu.Lock()
		if req.Time == nil {
			delete(w.alarms, req.ID)
		} else {
			w.alarms[req.ID] = *req.Time
		}
		h.saveAlarms(w)
		h.alarmMu.Unlock()
	})
}

// wakeDue wakes every sleeping worker that has an alarm due. Due entries are dropped
// first: workerd runs overdue alarms itself on start, and a wrapper report that never
// comes (a crash) must not make the host wake the worker forever.
func (h *Host) wakeDue(now time.Time) {
	h.mu.Lock()
	ws := make([]*Worker, 0, len(h.workers))
	for _, w := range h.workers {
		ws = append(ws, w)
	}
	h.mu.Unlock()
	for _, w := range ws {
		h.alarmMu.Lock()
		due := false
		for id, t := range w.alarms {
			if t <= now.UnixMilli() {
				due = true
				delete(w.alarms, id)
			}
		}
		if due {
			h.saveAlarms(w)
		}
		h.alarmMu.Unlock()
		if due {
			go func() {
				if _, err := h.acquire(w); err != nil {
					log.Printf("worker %s: wake for alarm failed: %v", w.Name, err)
					return
				}
				h.release(w)
			}()
		}
	}
}
