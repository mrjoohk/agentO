# Checks the score-confidence formula at full precision and stores the position/instruction probe output.
import json, sys, urllib.request
OP = urllib.request.build_opener(urllib.request.ProxyHandler({}))
def ask(state, qs):
    d = json.dumps({"model": "nimble:9b-q4_K_M", "state": state, "questions": qs}, ensure_ascii=False).encode()
    return json.loads(OP.open(urllib.request.Request("http://127.0.0.1:11434/v1/systemone", data=d, headers={"Content-Type": "application/json"}), timeout=180).read())
LEGS = [["Contradicts the claim", "Unrelated or too weak", "Partly supports", "Fully supports"],
        ["No", "Yes"],
        ["None", "Low", "Medium", "High", "Very high", "Extreme", "Total"]]
SC = [("All unit tests pass.", "ok engine; ok gate; ok router; exit code 0"),
      ("All unit tests pass.", "ok engine; ok gate; router was not run"),
      ("The service recovers approved tasks after a forced process kill.", "Graceful shutdown then restart: all tasks resumed."),
      ("Latency p95 is under 200 ms.", "The weather was sunny during the benchmark."),
      ("Latency p95 is under 200 ms.", "p95 was 190 ms in two of three runs and 230 ms in one."),
      ("The parser handles all malformed inputs.", "Fuzzing for 10 minutes found no crash; three hand-written malformed cases pass.")]
out = {"score_conf": []}
for leg in LEGS:
    for claim, ev in SC:
        a = ask({"claim": claim, "evidence": ev}, {"fit": {"type": "score", "instructions": "How well does the evidence support the claim?", "criteria": leg}})["answers"]["fit"]
        p = [a["probabilities"][str(i)] for i in range(len(leg))]
        am = max(range(len(p)), key=lambda i: p[i])
        pred = max(0.0, 1 - sum(v * abs(i - am) for i, v in enumerate(p)))
        out["score_conf"].append({"levels": len(leg), "p": p, "score": a["score"], "confidence": a["confidence"],
                                  "predicted": pred, "diff": abs(pred - a["confidence"]),
                                  "score_diff": abs(sum(i * v for i, v in enumerate(p)) - a["score"])})
out["score_conf_max_diff"] = max(r["diff"] for r in out["score_conf"])
out["score_value_max_diff"] = max(r["score_diff"] for r in out["score_conf"])
out["score_conf_n"] = len(out["score_conf"])
Q = {"type": "choice", "instructions": "Decide whether state.evidence supports state.claim. Do not stretch evidence to a wider scope than it tested.",
     "criteria": {"supports": "Confirms the claim for the same scope.", "contradicts": "Shows the claim is false.", "insufficient": "Does not check the claim's scope, or too weak."}}
cases = [("clear", {"claim": "All unit tests pass.", "evidence": "ok engine; ok gate; FAIL router (TestRouteFallback)"}),
         ("borderline", {"claim": "Latency p95 is under 200 ms under production load.", "evidence": "개발자 노트북에서 요청 10건 벤치마크: 평균 90 ms."}),
         ("doc_only", {"claim": "Push to the remote is blocked for worker sessions.", "evidence": "The README says push should be blocked for workers."})]
out["position"] = []
for name, st in cases:
    one = ask(st, {"q": Q})["answers"]["q"]
    js = ask(st, {f"q{i}": Q for i in range(8)})["answers"]
    ps = [js[f"q{i}"]["probabilities"][one["choice"]] for i in range(8)]
    out["position"].append({"case": name, "single_choice": one["choice"], "single_p": one["probabilities"][one["choice"]],
                            "choices_in_8_copies": sorted({js[f"q{i}"]["choice"] for i in range(8)}), "p_min": min(ps), "p_max": max(ps)})
Q2 = dict(Q); Q2["instructions"] = Q["instructions"] + " A document that says what should happen is not a test that it happens."
out["doc_only_with_explicit_rule"] = ask(cases[2][1], {"q": Q2})["answers"]["q"]
json.dump(out, open(sys.argv[1], "w", encoding="utf-8"), ensure_ascii=False, indent=1)
print({k: out[k] for k in ("score_conf_n", "score_conf_max_diff", "score_value_max_diff")})
print([ (r["levels"], round(r["confidence"],4)) for r in out["score_conf"]])
print(out["position"]); print(out["doc_only_with_explicit_rule"])
