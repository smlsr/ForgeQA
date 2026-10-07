// Package queue is the read model of the agent work queue behind
// GET /v1/queue/work and GET /v1/dashboard: the validated filter values, the
// keyset cursor of the list, and how the work states group for the dashboard.
//
// It reads the state machine of pkg/lib/workqueue and never changes a state;
// the worker is the only writer.
package queue
