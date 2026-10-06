// Package redact masks secrets and personal data before text leaves a process.
//
// Every log line, trace attribute, bus payload and rendered report passes
// through this package, so a leaked token needs two mistakes instead of one.
// String masks Bearer tokens, JWT-like strings, Luhn-valid card numbers
// (13-19 digits), emails when REDACT_PII is true, and every value passed to
// RegisterSecret. Map, Any and JSON apply the same rules deeply and also
// replace the value of any key named authorization, password, secret, token,
// api_key or value. All masks are idempotent. Test_NoLeak is the shared
// assertion other packages use in their own leak tests.
package redact
