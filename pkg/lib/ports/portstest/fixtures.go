package portstest

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"

func sampleTicket() common.Ticket {
	return common.Ticket{
		Key:       "ABC-1",
		Summary:   "Retry failed webhooks",
		IssueType: common.IssueTypeStory,
		Why:       "Dropped webhooks lose customer events.",
		What:      "Retry delivery with exponential backoff.",
		AcceptanceCriteria: []common.AcceptanceCriterion{
			{ID: "AC-1", Number: 1, Kind: common.AcKindHappy, Text: "Given a failed delivery, when the retry runs, then the event is delivered."},
			{ID: "AC-2", Number: 2, Kind: common.AcKindNegative, Text: "Given five failures, when the retry runs, then the event is parked."},
		},
	}
}

func sampleRun() common.Run {
	return common.Run{ID: "01RUN", ProjectID: "01PROJ", TicketRef: "ABC-1", Pass: 1}
}

func sampleCase() common.TestCase {
	return common.TestCase{ID: "TC-1", ACIDs: []string{"AC-1"}, Kind: common.TestKindApi, Steps: []string{"post an event", "break the endpoint"}, Expected: []string{"event accepted", "event delivered after retry"}}
}
