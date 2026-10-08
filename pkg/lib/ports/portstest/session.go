package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// scratchSession is a session for suites of ports that run inside one
// (Harness, Verifiers, TwowayDriver); it is always the fake sandbox's.
func scratchSession(t T) ports.Session {
	t.Helper()
	s, err := fakes.NewSandbox().Start(ctx(), common.SandboxSpec{Image: "skill-base"})
	fatalIf(t, err, "start scratch session")
	return s
}
