package bus

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	dapr "github.com/dapr/go-sdk/client"

	pb "github.com/dapr/dapr/pkg/proto/runtime/v1"
)

func repoRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test directory")
		}
		dir = parent
	}
}

func runStarted() map[string]any {
	return map[string]any{
		"runId": "01JABC", "projectId": "prj_1", "ticketRef": "FQA-1",
		"pass": "A", "mode": "server", "phase": "intake",
	}
}

type sentEvent struct {
	component   string
	topic       string
	contentType string
	data        []byte
}

// stubSidecar stands in for the Dapr gRPC client: it records every publish and
// can forward it to a function that plays the receiving sidecar.
type stubSidecar struct {
	mu      sync.Mutex
	sent    []sentEvent
	err     error
	forward func(sentEvent)
}

func (s *stubSidecar) PublishEvent(_ context.Context, pubsubName, topicName string, data interface{}, opts ...dapr.PublishEventOption) error {
	req := &pb.PublishEventRequest{}
	for _, o := range opts {
		o(req)
	}
	s.mu.Lock()
	if s.err != nil {
		err := s.err
		s.mu.Unlock()
		return err
	}
	ev := sentEvent{component: pubsubName, topic: topicName, contentType: req.DataContentType, data: data.([]byte)}
	s.sent = append(s.sent, ev)
	fwd := s.forward
	s.mu.Unlock()
	if fwd != nil {
		fwd(ev)
	}
	return nil
}

func (s *stubSidecar) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sent)
}
