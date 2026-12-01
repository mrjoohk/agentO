# Verifies the observed score-confidence rule: max(0, 1 - n*sum(p_i*|i-argmax|)/floor(n^2/4)) for 2..10 levels.
import json, sys, urllib.request
OP = urllib.request.build_opener(urllib.request.ProxyHandler({}))
def ask(state, qs):
    d = json.dumps({"model": "nimble:9b-q4_K_M", "state": state, "questions": qs}).encode()
    return json.loads(OP.open(urllib.request.Request("http://127.0.0.1:11434/v1/systemone", data=d, headers={"Content-Type": "application/json"}), timeout=180).read())
def rule(p):
    n = len(p); am = max(range(n), key=lambda i: p[i])
    return max(0.0, 1 - n * sum(v * abs(i - am) for i, v in enumerate(p)) / (n * n // 4))
saved = json.load(open(sys.argv[1], encoding="utf-8"))["score_conf"]
out = {"saved_rows": len(saved), "saved_max_diff": max(abs(rule(r["p"]) - r["confidence"]) for r in saved), "live": []}
SC = [("All unit tests pass.", "ok engine; ok gate; router was not run"),
      ("Latency p95 is under 200 ms.", "p95 was 190 ms in two of three runs and 230 ms in one."),
      ("The parser handles all malformed inputs.", "Fuzzing for 10 minutes found no crash; three hand-written malformed cases pass.")]
for n in range(2, 11):
    leg = [f"Support level {i} of {n - 1}" for i in range(n)]
    for claim, ev in SC:
        a = ask({"claim": claim, "evidence": ev}, {"fit": {"type": "score", "instructions": "How well does the evidence support the claim?", "criteria": leg}})["answers"]["fit"]
        p = [a["probabilities"][str(i)] for i in range(n)]
        out["live"].append({"levels": n, "p": p, "confidence": a["confidence"], "rule": rule(p), "diff": abs(rule(p) - a["confidence"])})
out["live_rows"] = len(out["live"]); out["live_max_diff"] = max(r["diff"] for r in out["live"])
json.dump(out, open(sys.argv[2], "w", encoding="utf-8"), indent=1)
print({k: out[k] for k in ("saved_rows", "saved_max_diff", "live_rows", "live_max_diff")})
print(sorted({(r["levels"], round(r["confidence"], 3)) for r in out["live"]}))
