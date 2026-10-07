package sandbox

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"

// Fake is the in-memory sandbox for stage unit tests. It records every call,
// returns scripted Exec results (OnExec), consults a ports.Policy when one is
// set (WithPolicy) and keeps files and a rename-unaware diff in memory.
type Fake = fakes.Sandbox

// NewFake returns a Fake with no scripted commands and no policy.
func NewFake() *Fake { return fakes.NewSandbox() }
