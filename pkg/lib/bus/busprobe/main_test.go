package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

func TestBusprobe_StoresDeliveredEvents(t *testing.T) {
	s := &store{}
	sub, err := newSubscriber(func(string) string { return "" }, s)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newHandler(sub, s))
	defer srv.Close()

	fb := bus.NewFakeBus("qa-api")
	_ = fb.Subscribe("probe", bus.TypeRunStarted, func(ctx context.Context, e bus.CloudEvent) error {
		raw, _ := json.Marshal(e)
		resp, err := http.Post(srv.URL+bus.EventsPathPrefix+e.Type, "application/cloudevents+json", strings.NewReader(string(raw)))
		if err != nil {
			return err
		}
		return resp.Body.Close()
	})
	data := map[string]any{"runId": "r1", "projectId": "p1", "ticketRef": "FQA-1", "pass": "A", "mode": "server", "phase": "intake"}
	if err := fb.Publish(context.Background(), bus.Event{Type: bus.TypeRunStarted, Data: data}); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Get(srv.URL + "/received")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var got []bus.CloudEvent
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Source != "forge-qa/qa-api" {
		t.Fatalf("received %+v", got)
	}
	if h, err := http.Get(srv.URL + "/healthz"); err != nil || h.StatusCode != http.StatusOK {
		t.Fatalf("healthz: %v %v", h, err)
	}
}

func TestBusprobe_RejectsUnknownType(t *testing.T) {
	_, err := newSubscriber(func(k string) string {
		if k == "QA_PROBE_TYPES" {
			return "com.forgeqa.made.up"
		}
		return ""
	}, &store{})
	if err == nil {
		t.Fatal("unknown type accepted")
	}
}
