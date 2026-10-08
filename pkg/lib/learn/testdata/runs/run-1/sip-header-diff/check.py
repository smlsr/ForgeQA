import json, os, sys

expected = open(os.environ["VERIFIER_INPUT_EXPECTED"]).read().splitlines()
observed = open(os.environ["VERIFIER_INPUT_OBSERVED"]).read().splitlines()
missing = [h for h in expected if h not in observed]
extra = [h for h in observed if h not in expected]
os.makedirs("out", exist_ok=True)
json.dump({"missing": missing, "unexpected": extra}, open("out/diff.json", "w"))
sys.exit(1 if missing or extra else 0)
