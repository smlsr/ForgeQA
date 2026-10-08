package models

import (
	"context"
	"errors"
	"testing"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestModels_AC6_LedgerSinksRefuseEntriesWithoutProjectOrKind(t *testing.T) {
	m := &MemoryLedger{}
	for _, e := range []common.LedgerEntry{{Kind: "model_call"}, {ProjectID: "p"}} {
		if err := m.Append(context.Background(), e); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("Append(%+v) = %v, want ErrInvalid", e, err)
		}
	}
	if len(m.Entries()) != 0 {
		t.Error("a refused entry was stored")
	}
}

func TestModels_AC6_MemoryLedgerTotalsSpendPerRunAndProject(t *testing.T) {
	m := &MemoryLedger{}
	for _, e := range []common.LedgerEntry{
		{ProjectID: "p1", RunID: "r1", Kind: "model_call", CostUsdMicros: 10},
		{ProjectID: "p1", RunID: "r1", Kind: "model_call", CostUsdMicros: 5},
		{ProjectID: "p1", RunID: "r2", Kind: "model_call", CostUsdMicros: 100},
		{ProjectID: "p2", RunID: "r1", Kind: "model_call", CostUsdMicros: 1000},
	} {
		if err := m.Append(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := m.RunSpend(context.Background(), "p1", "r1"); got != 15 {
		t.Errorf("spend = %d, want 15", got)
	}
}

type brokenPublisher struct{}

func (brokenPublisher) Publish(context.Context, bus.Event) error { return errors.New("bus down") }

func TestModels_AC6_ALedgerEventFailureDoesNotFailTheAppend(t *testing.T) {
	inner := &MemoryLedger{}
	sink := EventedSink{Inner: inner, Publisher: brokenPublisher{}, Logger: zerolog.Nop()}
	e := common.LedgerEntry{ProjectID: "p", RunID: "r", Kind: "model_call"}
	if err := sink.Append(context.Background(), e); err != nil {
		t.Fatalf("Append = %v", err)
	}
	if len(inner.Entries()) != 1 {
		t.Error("the row must be written even when the event cannot be")
	}
	if err := sink.Append(context.Background(), common.LedgerEntry{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("invalid entry = %v", err)
	}
	if err := (EventedSink{Inner: inner}).Append(context.Background(), e); err != nil {
		t.Errorf("no publisher = %v", err)
	}
}

func TestModels_AC6_MemoryRoutesListAndUpsert(t *testing.T) {
	m := NewMemoryRoutes()
	m.Put(Route{Logical: LogicalJudge, Provider: ProviderMock, Model: "platform"})
	m.Put(Route{Logical: LogicalPlanner, Provider: ProviderMock, Model: "platform"})
	m.Put(Route{ProjectID: "other", Logical: LogicalAuthor, Provider: ProviderMock, Model: "other"})
	if err := m.Upsert(context.Background(), "p1", []Route{{Logical: LogicalJudge, Provider: ProviderOpenAI, Model: "mine"}}); err != nil {
		t.Fatal(err)
	}
	list, _ := m.List(context.Background(), "p1")
	if len(list) != 3 || list[0].Logical != LogicalJudge || list[0].Source != SourceProject || list[1].Source != SourcePlatform {
		t.Errorf("list = %+v", list)
	}
	bad := []Route{{Logical: "gpt", Provider: ProviderMock, Model: "m"}, {Logical: LogicalJudge, Provider: "acme", Model: "m"},
		{Logical: LogicalJudge, Provider: ProviderMock}, {Logical: LogicalJudge, Provider: ProviderMock, Model: "m", PriceInMicrosPer1k: -1}}
	for _, rt := range bad {
		if err := m.Upsert(context.Background(), "p1", []Route{rt}); !errors.Is(err, ErrInvalid) {
			t.Errorf("Upsert(%+v) = %v", rt, err)
		}
	}
	if err := m.Upsert(context.Background(), "", nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty project = %v", err)
	}
}
