// Package applicability is S05a: it decides, for one run, which kinds of test
// apply and records why. Nothing is mandatory. A logger-only ticket never loads
// a browser or a SIP stack (acceptance query Q8), and voice is strictly opt-in.
//
// Precedence, strongest last:
//
//  1. The project default for a kind (auto, always or never).
//  2. The rule table, one rule per kind (rules.go).
//  3. The model tie-break, only for a kind whose rule answered "maybe".
//  4. A human override, recorded with the actor.
//
// The package is pure: it reads no file, opens no connection and keeps no
// state between calls. Facts the impact set does not carry arrive as
// [RepoFacts]; W-010 fills them from the code index and calls [Engine] at the
// end of S05, before S06.
package applicability
