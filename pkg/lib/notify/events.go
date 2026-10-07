package notify

import (
	"net/url"
	"strings"
)

// Events a project can subscribe to. The names are the bus event types of
// docs/technical/contracts/BUS_EVENTS.md without the com.forgeqa. prefix;
// budget_stop is raised by the worker's budget guard and is not a bus type.
const (
	EventRunFinished            = "run.finished"
	EventRunKickedBack          = "run.kicked_back"
	EventQueueEnqueued          = "queue.enqueued"
	EventQueueDecided           = "queue.decided"
	EventQueueSLABreached       = "queue.sla_breached"
	EventClarificationRequested = "clarification.requested"
	EventApprovalRequested      = "approval.requested"
	EventApprovalDecided        = "approval.decided"
	EventStrategyProposed       = "strategy.proposed"
	EventScoutFinished          = "scout.finished"
	EventBudgetStop             = "budget_stop"

	// eventRateLimited is the summary the notifier sends after it dropped
	// messages. It is not subscribable.
	eventRateLimited = "rate_limited"
)

// Channels a notification row can name.
const (
	ChannelSlack   = "slack"
	ChannelTeams   = "teams"
	ChannelEmail   = "email"
	ChannelWebhook = "webhook"
)

const busTypePrefix = "com.forgeqa."

// allowed lists, per event, the payload keys a template may use. Everything
// else in the payload is dropped before rendering: no ticket bodies, prompts,
// PR references or free-form detail ever reach a chat. The same list serves
// every channel of the event.
var allowed = map[string][]string{
	EventRunFinished:            {"runId", "ticketRef", "overall", "pass"},
	EventRunKickedBack:          {"runId", "ticketRef", "reason", "missing"},
	EventQueueEnqueued:          {"queueId", "runId", "overall", "slaDueAt"},
	EventQueueDecided:           {"queueId", "runId", "state", "overall", "actor"},
	EventQueueSLABreached:       {"queueId", "runId"},
	EventClarificationRequested: {"clarificationId", "runId", "ticketRef", "questionCount"},
	EventApprovalRequested:      {"approvalId", "kind", "runId", "subject"},
	EventApprovalDecided:        {"approvalId", "kind", "state", "actor"},
	EventStrategyProposed:       {"proposalId", "kind"},
	EventScoutFinished:          {"scoutRunId", "proposalCount"},
	EventBudgetStop:             {"runId", "ticketRef", "spentUsdMicros", "budgetUsdMicros"},
	eventRateLimited:            {"dropped", "windowStart"},
}

var titles = map[string]string{
	EventRunFinished:            "QA run finished",
	EventRunKickedBack:          "QA run kicked back",
	EventQueueEnqueued:          "Item added to the manual QA queue",
	EventQueueDecided:           "Manual QA decision recorded",
	EventQueueSLABreached:       "Manual QA SLA breached",
	EventClarificationRequested: "Clarification requested",
	EventApprovalRequested:      "Approval requested",
	EventApprovalDecided:        "Approval decided",
	EventStrategyProposed:       "Strategy proposed",
	EventScoutFinished:          "Scout finished",
	EventBudgetStop:             "Run stopped at its budget",
	eventRateLimited:            "Notifications dropped (rate limit)",
}

// Events returns every event a project can subscribe to, in a stable order.
func Events() []string {
	return []string{
		EventRunFinished, EventRunKickedBack, EventQueueEnqueued, EventQueueDecided,
		EventQueueSLABreached, EventClarificationRequested, EventApprovalRequested,
		EventApprovalDecided, EventStrategyProposed, EventScoutFinished, EventBudgetStop,
	}
}

// AllowedKeys returns the payload keys the templates of event may use, or nil
// when the event is unknown.
func AllowedKeys(event string) []string {
	if event == eventRateLimited {
		return nil
	}
	return append([]string(nil), allowed[normalizeEvent(event)]...)
}

// normalizeEvent turns a bus type (com.forgeqa.run.finished) into the event
// name used here and in qa_notifications.event.
func normalizeEvent(event string) string {
	return strings.TrimPrefix(strings.TrimSpace(event), busTypePrefix)
}

func subscribable(event string) bool {
	_, ok := allowed[event]
	return ok && event != eventRateLimited
}

// linkPath is the console page an event points at (FORGEQA/spec/SCREENS.md).
func linkPath(event string, data map[string]any) string {
	runID, _ := data["runId"].(string)
	switch event {
	case EventRunFinished, EventRunKickedBack, EventBudgetStop:
		if runID != "" {
			return "/qa/runs/" + url.PathEscape(runID)
		}
		return "/qa/queue"
	case EventQueueEnqueued, EventQueueDecided, EventQueueSLABreached:
		return "/qa/queue/manual"
	case EventClarificationRequested:
		return "/qa/clarifications"
	case EventApprovalRequested, EventApprovalDecided:
		return "/qa/approvals"
	case EventStrategyProposed:
		return "/qa/strategies"
	case EventScoutFinished:
		return "/qa/scout"
	default:
		return "/qa/config"
	}
}

// samples are the payloads Test sends: obviously synthetic values.
var samples = map[string]map[string]any{
	EventRunFinished:            {"runId": "01SAMPLERUN", "ticketRef": "SAMPLE-1", "overall": "pass", "pass": 1},
	EventRunKickedBack:          {"runId": "01SAMPLERUN", "ticketRef": "SAMPLE-1", "reason": "missing acceptance criteria", "missing": []any{"AC list"}},
	EventQueueEnqueued:          {"queueId": "01SAMPLEQUEUE", "runId": "01SAMPLERUN", "overall": "risk", "slaDueAt": "2026-01-01T12:00:00Z"},
	EventQueueDecided:           {"queueId": "01SAMPLEQUEUE", "runId": "01SAMPLERUN", "state": "accepted", "overall": "risk", "actor": "sample-user"},
	EventQueueSLABreached:       {"queueId": "01SAMPLEQUEUE", "runId": "01SAMPLERUN"},
	EventClarificationRequested: {"clarificationId": "01SAMPLECLAR", "runId": "01SAMPLERUN", "ticketRef": "SAMPLE-1", "questionCount": 2},
	EventApprovalRequested:      {"approvalId": "01SAMPLEAPPR", "kind": "plan", "runId": "01SAMPLERUN", "subject": "Sample plan"},
	EventApprovalDecided:        {"approvalId": "01SAMPLEAPPR", "kind": "plan", "state": "approved", "actor": "sample-user"},
	EventStrategyProposed:       {"proposalId": "01SAMPLEPROP", "kind": "retire"},
	EventScoutFinished:          {"scoutRunId": "01SAMPLESCOUT", "proposalCount": 3},
	EventBudgetStop:             {"runId": "01SAMPLERUN", "ticketRef": "SAMPLE-1", "spentUsdMicros": 25000000, "budgetUsdMicros": 25000000},
}
