# sip-header-diff

Diffs the SIP INVITE headers of a capture against the expected set.

Usage: `python3 check.py` with `VERIFIER_INPUT_EXPECTED` and `VERIFIER_INPUT_OBSERVED` set. Exit 0 when the headers match, 1 when they differ; `out/diff.json` lists missing, changed and unexpected headers.
