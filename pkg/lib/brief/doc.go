// Package brief is the research loop behind stage S03b. A read-only sandbox
// holds the repository at the run's ref; a [Researcher] (the qa-researcher
// model behind [ModelResearcher]) calls the [Toolbox] tools until it returns a
// [Brief], answering "what must a tester understand to validate these
// acceptance criteria". [Worker] bounds the loop by tokens, wall time and tool
// calls, never lets a write through, and checks the how-to commands it was told
// came from MEMORY.
//
// The Brief keeps every field of schemas/code-brief.json and adds the richer
// ones the ticket asks for beside them; see [Brief].
package brief
