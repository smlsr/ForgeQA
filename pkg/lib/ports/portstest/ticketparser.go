package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// TicketParserSuite runs the TicketParser conformance cases.
func TicketParserSuite(t T, newParser func() ports.TicketParser) {
	t.Helper()
	run(t, "render_then_parse_round_trips_the_core_sections", func(t T) {
		p := newParser()
		want := sampleTicket()
		md, err := p.Render(ctx(), want)
		fatalIf(t, err, "Render")
		got, err := p.Parse(ctx(), common.TicketSourcePasted, []byte(md))
		fatalIf(t, err, "Parse")
		if got.Summary != want.Summary || got.Why != want.Why || got.What != want.What {
			t.Errorf("round trip lost text: summary %q why %q what %q", got.Summary, got.Why, got.What)
		}
		if len(got.AcceptanceCriteria) != 2 || got.AcceptanceCriteria[0].ID != "AC-1" || got.AcceptanceCriteria[1].Kind != common.AcKindNegative {
			t.Errorf("round trip lost acceptance criteria: %+v", got.AcceptanceCriteria)
		}
	})
	run(t, "empty_input_is_invalid", func(t T) {
		_, err := newParser().Parse(ctx(), common.TicketSourcePasted, nil)
		wantErr(t, err, ports.ErrInvalid, "Parse(empty)")
	})
	run(t, "parse_records_the_source", func(t T) {
		p := newParser()
		md, err := p.Render(ctx(), sampleTicket())
		fatalIf(t, err, "Render")
		got, err := p.Parse(ctx(), common.TicketSourceFile, []byte(md))
		fatalIf(t, err, "Parse")
		if got.Source != common.TicketSourceFile {
			t.Errorf("Source = %q, want file", got.Source)
		}
	})
}
