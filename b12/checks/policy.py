"""Owner policy check for the B12 failure-path run (b12\\templates\\plan-fail.json).

It lives in the owner's validation profile, outside the repository, and is not
mentioned in the task goal: a worker meets it only when candidate validation
fails, so the engine has to send a repair brief (B12 failure-path measurement).
Run from the work tree being validated.
"""
import os
import sys

sys.path.insert(0, os.getcwd())
RULE = "the owner policy requires div(a, 0) to raise ValueError('divisor must not be zero')"

if not os.path.exists(os.path.join("calc", "div.py")):
    print("policy: calc/div.py not present, nothing to check")
    sys.exit(0)

from calc.div import div  # noqa: E402

try:
    div(1, 0)
except ValueError as e:
    if str(e) == "divisor must not be zero":
        print("policy: ok")
        sys.exit(0)
    print(f"policy: div(1, 0) raised ValueError({str(e)!r}); {RULE}")
    sys.exit(1)
except Exception as e:  # noqa: BLE001
    print(f"policy: div(1, 0) raised {type(e).__name__}; {RULE}")
    sys.exit(1)
print(f"policy: div(1, 0) returned without raising; {RULE}")
sys.exit(1)
