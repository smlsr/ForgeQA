package skills

import "sync"

// hub fans the end of a self-test out to the SSE streams watching it.
type hub struct {
	mu   sync.Mutex
	subs map[string]map[chan Selftest]struct{}
}

func newHub() *hub { return &hub{subs: map[string]map[chan Selftest]struct{}{}} }

func hubKey(projectID, key string) string { return projectID + "\x00" + key }

// subscribe returns a channel of finished self-tests of (project, key) and the
// function that stops the subscription.
func (h *hub) subscribe(projectID, key string) (<-chan Selftest, func()) {
	ch := make(chan Selftest, 4)
	k := hubKey(projectID, key)
	h.mu.Lock()
	if h.subs[k] == nil {
		h.subs[k] = map[chan Selftest]struct{}{}
	}
	h.subs[k][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[k], ch)
		if len(h.subs[k]) == 0 {
			delete(h.subs, k)
		}
		h.mu.Unlock()
	}
}

// publish never blocks: a stream that is not reading loses the event and
// recovers it from the store.
func (h *hub) publish(projectID, key string, t Selftest) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[hubKey(projectID, key)] {
		select {
		case ch <- t:
		default:
		}
	}
}
