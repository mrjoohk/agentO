# Follow-up probes: confidence formula, token accounting per question, context threshold, 8-question timing.
# Usage: python -I measure_followup.py <model_tag> <first_result_json> <out_json>
import json, math, sys, time, urllib.request, urllib.error

BASE = "http://127.0.0.1:11434"
MODEL, FIRST, OUT = sys.argv[1], sys.argv[2], sys.argv[3]
OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def ask(state, questions):
    data = json.dumps({"model": MODEL, "state": state, "questions": questions}, ensure_ascii=False).encode("utf-8")
    req = urllib.request.Request(BASE + "/v1/systemone", data=data, method="POST",
                                 headers={"Content-Type": "application/json"})
    t0 = time.perf_counter()
    try:
        with OPENER.open(req, timeout=300) as r:
            raw, status = r.read(), r.status
    except urllib.error.HTTPError as e:
        raw, status = e.read(), e.code
    return status, json.loads(raw), time.perf_counter() - t0, len(data)


def entropy_conc(vals):
    n = len(vals)
    h = -sum(v * math.log(v) for v in vals if v > 0)
    return 1 - h / math.log(n)


def pmax_conc(vals):
    n = len(vals)
    return (max(vals) - 1 / n) / (1 - 1 / n)


res = {}

# a. confidence formula on the 24 smoke answers of the first run
first = json.load(open(FIRST, encoding="utf-8"))
rows = []
for r in first["smoke"]:
    for lang in ("en", "ko"):
        v = list(r[lang]["p"].values())
        rows.append({"conf": r[lang]["conf"], "d_entropy": abs(entropy_conc(v) - r[lang]["conf"]),
                     "d_pmax": abs(pmax_conc(v) - r[lang]["conf"]), "sum_err": abs(sum(v) - 1)})
res["choice_conf"] = {"n": len(rows), "max_d_entropy": max(x["d_entropy"] for x in rows),
                      "max_d_pmax": max(x["d_pmax"] for x in rows), "max_sum_err": max(x["sum_err"] for x in rows)}

# b. score confidence on varied cases
LEG = ["Contradicts the claim", "Unrelated or too weak", "Partly supports", "Fully supports"]
SC = [
    ("All unit tests pass.", "ok engine; ok gate; ok router; exit code 0"),
    ("All unit tests pass.", "ok engine; ok gate; router was not run"),
    ("The service recovers approved tasks after a forced process kill.", "Graceful shutdown then restart: all tasks resumed."),
    ("Latency p95 is under 200 ms.", "The weather was sunny during the benchmark."),
    ("Latency p95 is under 200 ms.", "p95 was 190 ms in two of three runs and 230 ms in one."),
    ("The parser handles all malformed inputs.", "Fuzzing for 10 minutes found no crash; three hand-written malformed cases pass."),
]
srows = []
for claim, ev in SC:
    st, js, dt, _ = ask({"claim": claim, "evidence": ev},
                        {"fit": {"type": "score", "instructions": "How well does the evidence support the claim?", "criteria": LEG}})
    a = js["answers"]["fit"]
    p = [a["probabilities"][str(i)] for i in range(len(LEG))]
    wm = sum(i * v for i, v in enumerate(p))
    am = max(range(len(p)), key=lambda i: p[i])
    spread = (len(p) - 1)
    var = sum(v * (i - wm) ** 2 for i, v in enumerate(p))
    srows.append({"p": [round(x, 6) for x in p], "score": a["score"], "confidence": a["confidence"],
                  "d_score_wm": abs(wm - a["score"]),
                  "cand_entropy": entropy_conc(p), "cand_pmax": pmax_conc(p),
                  "cand_1_minus_dist_argmax": 1 - abs(a["score"] - am),
                  "cand_1_minus_dist_round": 1 - abs(a["score"] - round(a["score"])),
                  "cand_1_minus_mad": 1 - sum(v * abs(i - wm) for i, v in enumerate(p)),
                  "cand_1_minus_std_norm": 1 - math.sqrt(var) / (spread / 2),
                  "cand_1_minus_var_norm": 1 - var / ((spread / 2) ** 2)})
res["score_rows"] = srows

# c. token accounting vs number of questions
Q = {"type": "choice", "instructions": "Decide whether state.evidence supports state.claim.",
     "criteria": {"supports": "Confirms the claim.", "contradicts": "Shows the claim is false.", "insufficient": "Cannot decide."}}
case = {"claim": "All unit tests pass on the candidate commit.", "evidence": "ok engine; ok gate; FAIL router (TestRouteFallback)"}
acct = []
for n in (1, 2, 4, 8, 16):
    st, js, dt, nb = ask(case, {f"q{i}": Q for i in range(n)})
    acct.append({"n_questions": n, "status": st, "input_tokens": (js.get("usage") or {}).get("input_tokens"),
                 "elapsed_s": round(dt, 3), "request_bytes": nb,
                 "same_answers": len({json.dumps(v, sort_keys=True) for v in js.get("answers", {}).values()}) == 1})
res["token_accounting"] = acct

# d. large state with several questions: is the context limit per rendered prompt or per request?
LINE = "=== RUN TestTask_{i:04d} --- PASS: TestTask_{i:04d} (0.0{d}s) worker session resumed after restart; attempt {i} kept base sha\n"


def filler_lines(k):
    return "".join(LINE.format(i=i, d=i % 10) for i in range(k))


big = []
for n in (1, 2, 4):
    st, js, dt, nb = ask({"claim": case["claim"], "evidence": filler_lines(150)}, {f"q{i}": Q for i in range(n)})
    big.append({"n_questions": n, "status": st, "input_tokens": (js.get("usage") or {}).get("input_tokens"),
                "error": js.get("error"), "elapsed_s": round(dt, 3), "request_bytes": nb})
res["big_state_multi_q"] = big

# e. context threshold: largest accepted and smallest rejected prompt (1 question), by number of log lines
lo, hi = 150, 260
st, js, _, _ = ask({"claim": case["claim"], "evidence": filler_lines(lo)}, {"q": Q})
lo_tok = js["usage"]["input_tokens"]
hi_err = None
while hi - lo > 1:
    mid = (lo + hi) // 2
    st, js, _, _ = ask({"claim": case["claim"], "evidence": filler_lines(mid)}, {"q": Q})
    if st == 200:
        lo, lo_tok = mid, js["usage"]["input_tokens"]
    else:
        hi, hi_err = mid, js.get("error")
res["context_threshold"] = {"largest_accepted_lines": lo, "largest_accepted_input_tokens": lo_tok,
                            "smallest_rejected_lines": hi, "smallest_rejected_error": hi_err}

# f. 8-question timing, each call
q8 = {f"q{i}": Q for i in range(8)}
t = []
for i in range(10):
    st, js, dt, _ = ask(case, q8)
    t.append(round(dt, 3))
res["warm_8q_each"] = t
t = []
for i in range(10):
    st, js, dt, _ = ask(case, {"q": Q})
    t.append(round(dt, 3))
res["warm_1q_each_after_8q"] = t

json.dump(res, open(OUT, "w", encoding="utf-8"), ensure_ascii=False, indent=1)
print(json.dumps(res, ensure_ascii=False, indent=1))
