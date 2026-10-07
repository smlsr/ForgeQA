# sip-header-diff

Diffs the SIP INVITE headers of a capture against the expected set.

Usage: set `VERIFIER_INPUT_EXPECTED` and `VERIFIER_INPUT_OBSERVED`, then run `python3 check.py`. Exit 1 means a difference; see `out/diff.json`.
