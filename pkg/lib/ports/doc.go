// Package ports freezes every interface an engine or adapter of FORGE-QA
// implements. It holds interfaces, the Deps struct that gathers them and the
// registry composition roots build Deps from. It holds no implementation.
//
// A ticket that consumes another area's behaviour depends on the port here and
// tests with the fake in pkg/lib/ports/fakes, never on the implementation. The
// ticket that implements a port runs the matching suite in
// pkg/lib/ports/portstest against its real code and registers it with
// Register in the composition root of each process that links it
// (cmd/qa-api/wire.go, cmd/qa-worker/wire.go, cmd/qa-poller/wire.go).
//
// Rules every port follows: ctx context.Context is the first argument, error is
// the last result, types come from pkg/common, and this tree imports nothing but
// the standard library and pkg/common. docs/technical/contracts/PORTS.md lists
// every port with its owner ticket, fake and suite; a test fails when the two
// drift.
package ports
