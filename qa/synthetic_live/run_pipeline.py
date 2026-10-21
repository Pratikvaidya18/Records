#!/usr/bin/env python3
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Run the synthetic look-alike pack (qa/synthetic-live, made by
tools/synthetic_live/generate.py) through a running Records API, end to end:
intake of every file, mapping (header row, sums, templates), conversion,
validation at every tier (grouped), applicability, bundles with an output
check against the input, ECR/ESI/PT returns and qa/verify_ecr.py.

Usage: run_pipeline.py BASE_URL PACK_DIR OUT_DIR
  BASE_URL  e.g. http://127.0.0.1:8111 (a synthetic-only instance with TEST MODE checkout)
Writes OUT_DIR/results.json and prints a summary. Exit 1 when an intake
expectation of the manifest is not met or verify_ecr.py fails.
"""
import collections
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request
import uuid
import http.cookiejar
import zipfile
import io

BASE, PACK, OUT = sys.argv[1].rstrip("/") + "/api/v2", sys.argv[2], sys.argv[3]
os.makedirs(OUT, exist_ok=True)
HERE = os.path.dirname(os.path.abspath(__file__))


class Client:
    def __init__(self):
        self.op = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        self.csrf = ""

    def req(self, method, path, body=None, raw=None, ctype=None, headers=None):
        h = {"X-CSRF-Token": self.csrf}
        h.update(headers or {})
        data = None
        if body is not None:
            data, h["Content-Type"] = json.dumps(body).encode(), "application/json"
        elif raw is not None:
            data, h["Content-Type"] = raw, ctype
        t0 = time.time()
        try:
            r = self.op.open(urllib.request.Request(BASE + path, data=data, method=method, headers=h), timeout=900)
            code, b = r.status, r.read()
        except urllib.error.HTTPError as e:
            code, b = e.code, e.read()
        try:
            j = json.loads(b)
        except Exception:
            j = b
        return code, j, round(time.time() - t0, 2)

    def register(self, alias):
        c, j, _ = self.req("POST", "/auth/register", {"name": "Synthetic " + alias, "email": f"{alias.lower()}.{uuid.uuid4().hex[:6]}@synthetic.invalid",
                                                       "password": "synthetic-" + uuid.uuid4().hex, "org_name": "Synthetic " + alias, "org_kind": "company"})
        assert c == 201, (c, j)
        self.csrf = j["csrf"]

    def upload(self, path, fields):
        b = uuid.uuid4().hex
        parts = [f'--{b}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode() for k, v in fields.items()]
        parts.append(f'--{b}\r\nContent-Disposition: form-data; name="file"; filename="{os.path.basename(path)}"\r\nContent-Type: application/octet-stream\r\n\r\n'.encode()
                     + open(path, "rb").read() + b"\r\n")
        parts.append(f"--{b}--\r\n".encode())
        return self.req("POST", "/mapping/uploads", raw=b"".join(parts), ctype="multipart/form-data; boundary=" + b)


def cat(m):
    return re.sub(r"\d+(\.\d+)?", "N", re.sub(r'"[^"]*"|“[^”]*”', '"X"', str(m)))[:140]


manifest = json.load(open(os.path.join(PACK, "manifest.json")))
res = {"intake": [], "clients": {}}
failures = []

# ---------- 1. intake: every file / sheet of the manifest
cl = Client()
cl.register("intake")
for e in manifest["files"]:
    fields = {"sheet": e["sheet"]} if e.get("sheet") else {}
    c, j, dt = cl.upload(os.path.join(PACK, e["client"], e["file"]), fields)
    r = {"client": e["client"], "file": e["file"], "sheet": e.get("sheet"), "code": c, "secs": dt, "shape": e.get("shape", ""), "gap": e.get("gap", "")}
    if c == 201:
        cols = j["columns"]
        r.update(header_row=j["header_row"], rows=j["row_count"], ncols=len(cols),
                 status=dict(collections.Counter(x["status"] for x in cols)),
                 source=dict(collections.Counter(x["source"] for x in cols if x["status"] == "proposed")))
    else:
        r["error"] = j.get("code") if isinstance(j, dict) else str(j)[:60]
        r["message"] = str(j.get("message", j.get("error", ""))) if isinstance(j, dict) else ""
    ok = (c == 201) == bool(e["accept"])
    if ok and c == 201:
        ok = all(e.get(k) is None or r.get(k) == e[k] for k in ("header_row", "rows"))
    if ok and c != 201 and e.get("error"):
        ok = r["error"] == e["error"] and (not e.get("reason") or e["reason"] in r["message"])
    r["as_expected"] = ok
    if not ok:
        failures.append(f"intake {e['client']}/{e['file']}/{e.get('sheet')}: expected {e}, got {r}")
    res["intake"].append(r)


# ---------- 2..6 per client plan
def run_plan(plan):
    alias = plan["client"]
    out = os.path.join(OUT, alias)
    os.makedirs(out, exist_ok=True)
    rep = {"files": [], "datasets": []}
    cl = Client()
    cl.register(alias)
    c, j, _ = cl.req("POST", "/checkout", {"plan_id": "platinum", "tier": "platinum", "months": 12, "headcount": 100}, headers={"Idempotency-Key": "synthetic"})
    rep["checkout"] = c
    for l in plan["locations"]:
        regs = {"pf_code": "SYNPF0000001", "esi_code": "99000000000000001", "pt_registration": "SYNPT0001", "se": "SYNSE0001"}
        c, j, _ = cl.req("POST", "/locations", {"name": l["name"], "state": l["state"], "city": "Synthetic city", "address": "Synthetic address",
                                                "establishment_types": ["shop", "commercial"], "headcount": 40, "registrations": regs, "mw_zone": "Zone I"})
        if c != 201:
            rep.setdefault("location_errors", []).append(cat(j))
    c, locs, _ = cl.req("GET", "/locations")
    tpl = None
    for fi, f in enumerate(plan["files"]):
        fr = {"file": f["file"], "period": f["period"]}
        fields = {"sheet": f["sheet"]}
        if f.get("use_template") and tpl:
            fields["template_id"] = tpl
        c, j, dt = cl.upload(os.path.join(PACK, alias, f["file"]), fields)
        fr.update(upload=c, upload_secs=dt)
        if c != 201:
            fr["error"] = cat(j)
            rep["files"].append(fr)
            continue
        sid, cols = j["id"], j["columns"]
        fr.update(header_row=j["header_row"], rows=j["row_count"], ncols=len(cols),
                  proposed_by_source=dict(collections.Counter(x["source"] for x in cols if x["status"] == "proposed")),
                  status=dict(collections.Counter(x["status"] for x in cols)))
        if j.get("template"):
            fr["template_drift"] = {k: (len(v) if isinstance(v, list) else v) for k, v in j["template"]["drift"].items()}
        headers = [x["header"] for x in cols]
        m = {x["header"]: x["target"] for x in cols if x["status"] in ("proposed", "unused")}
        conf = collections.defaultdict(list)
        for x in cols:
            if x["status"] == "conflict" and x.get("candidates"):
                conf[x["candidates"][0]].append(x["header"])
        fr["conflicts"] = {t: len(h) for t, h in conf.items()}
        for t, hs in conf.items():
            m[sorted(hs, key=lambda h: (len(re.sub(r"[^a-z]", "", h.lower())), h))[0]] = t
        reviewer = 0
        for t, hs in (f.get("sum") or {}).items():
            for h in hs:
                if h in headers:
                    m[h] = t
                    reviewer += 1
        for h, t in (f.get("overrides") or {}).items():
            if h in headers:
                if t and t not in (f.get("sum") or {}):
                    for k in [k for k, v in m.items() if v == t]:
                        m[k] = ""
                m[h] = t
                reviewer += 1
        defaults = {"period": f["period"]}
        for k in [k for k, v in m.items() if v == "period"]:
            m[k] = ""
        if f.get("location"):
            defaults["location_name"] = f["location"]
            for k in [k for k, v in m.items() if v == "location_name"]:
                m[k] = ""
        if f.get("total_deductions_from") and "total_deductions" not in m.values():
            # a sheet without a total-deductions column: the only deduction is the total
            pass
        fr["reviewer_decisions"] = reviewer
        body = {"mappings": m, "defaults": defaults, "transforms": f.get("transforms") or {}, "dry_run": True, "name": f"{alias} {f['period']}"}
        c, j, dt = cl.req("POST", f"/mapping/uploads/{sid}/convert", body)
        fr["dry_run"] = c
        if c != 200:
            errs = j.get("errors", []) if isinstance(j, dict) else []
            fr["convert_errors"] = dict(collections.Counter(cat(x["message"]) for x in errs).most_common(12))
            fr["convert_error_count"] = len(errs)
            rep["files"].append(fr)
            continue
        body["dry_run"] = False
        c, j, dt = cl.req("POST", f"/mapping/uploads/{sid}/convert", body)
        fr.update(convert=c, convert_secs=dt, summary=j.get("summary") if isinstance(j, dict) else None)
        if c == 201:
            rep["datasets"].append({"id": j["dataset"]["id"], "period": f["period"]})
            if f.get("save_template") and not tpl:
                c2, j2, _ = cl.req("POST", "/mapping/templates", {"name": alias + " synthetic", "mappings": {h: t for h, t in m.items()},
                                                                  "transforms": f.get("transforms") or {}, "header_row": fr["header_row"]})
                fr["template_saved"] = c2
                tpl = j2.get("id") if c2 == 201 and isinstance(j2, dict) else None
        if f.get("use_template"):
            fr["template_hits"] = sum(1 for x in cols if x["source"] == "template")
        rep["files"].append(fr)
    if plan.get("batch"):
        rep["batch"] = run_batch(cl, alias, plan["batch"])
        if rep["batch"].get("dataset"):
            rep["datasets"].append({"id": rep["batch"]["dataset"], "period": plan["batch"]["period"], "batch": True})
    for d in rep["datasets"]:
        ds, per = d["id"], d["period"]
        c, dsj, _ = cl.req("GET", f"/datasets/{ds}")
        json.dump(dsj, open(os.path.join(out, f"dataset_{per}.json"), "w"))
        json.dump(locs, open(os.path.join(out, "locations.json"), "w"))
        emps = {e["code"] for e in (dsj.get("employees") or [])} if isinstance(dsj, dict) else set()
        d["employees"] = len(emps)
        v = {}
        for t in ("free", "basic", "premium", "platinum"):
            c, j, dt = cl.req("POST", "/validations", {"dataset_id": ds, "tier": t, "group": True})
            if c != 200:
                v[t] = {"code": c}
                continue
            fam = collections.Counter()
            for x in j["findings"]:
                fam[f"{x.get('family') or x['check']}|{x['severity']}"] += x.get("count") or 1
            v[t] = {"secs": dt, "checks": j["checks_run"], "shown": len(j["findings"]), "before_grouping": j.get("findings_before_grouping"),
                    "by_family": dict(fam.most_common(12)), "run_blocked": j.get("run_blocked", False), "register_blocks": len(j.get("register_blocks") or [])}
        d["validation"] = v
        c, j, dt = cl.req("POST", "/applicability", {"dataset_id": ds, "period_from": per, "period_to": per})
        d["applicability"] = {"code": c, "secs": dt, "by_state": dict(collections.Counter(x["state"] for x in j.get("items", []))) if c == 200 else None}
        t0 = time.time()
        c, j, _ = cl.req("POST", "/bundles", {"dataset_id": ds, "period_from": per, "period_to": per})
        b = {"code": c}
        if c == 202:
            bid = j["id"]
            while time.time() - t0 < 1500:
                c, bj, _ = cl.req("GET", f"/bundles/{bid}")
                if bj["status"] in ("done", "failed", "partial"):
                    break
                time.sleep(2)
            b.update(status=bj["status"], secs=round(time.time() - t0, 1), total=bj["total"], done=bj["done"], failed=bj["failed"],
                     errors=dict(collections.Counter(cat(x.get("error", "")) for x in bj["items"] if x["status"] == "failed").most_common(6)),
                     missing=sum(x.get("missing_count", 0) for x in bj["items"]))
            json.dump(bj, open(os.path.join(out, f"bundle_{per}.json"), "w"), indent=1)
            c, z, _ = cl.req("GET", f"/bundles/{bid}/download.zip")
            b["download"] = c
            if c == 200 and isinstance(z, bytes):
                b["reconcile"] = reconcile(z, emps, bj, locs)
        else:
            b["error"] = cat(j)
        d["bundle"] = b
        c, j, _ = cl.req("GET", f"/returns?from={per}&to={per}")
        gen = collections.Counter()
        ecr_dir = os.path.join(out, f"ecr_{per}")
        os.makedirs(ecr_dir, exist_ok=True)
        for it in (j.get("items") or []) if isinstance(j, dict) else []:
            if it.get("period") != per:
                continue
            c2, j2, _ = cl.req("POST", f"/returns/{it['id']}/generate", {"dataset_id": ds})
            gen[f"{it['obligation'][:45]}|{c2}|{j2.get('code', '') if isinstance(j2, dict) else ''}"] += 1
            if c2 == 200:
                if not any(fo["name"].endswith(".txt") for fo in j2.get("files") or []) and it["obligation"].startswith("EPF"):
                    d.setdefault("ecr_withheld", collections.Counter())
                    for x in j2.get("findings") or []:
                        d["ecr_withheld"][cat(x.get("message", x) if isinstance(x, dict) else x)] += 1
                for fo in j2.get("files") or []:
                    c3, b3, _ = cl.req("GET", f"/returns/{it['id']}/files/{fo['name']}")
                    if c3 == 200 and fo["name"].startswith("ECR_") and fo["name"].endswith(".txt"):
                        open(os.path.join(ecr_dir, fo["name"]), "wb").write(b3 if isinstance(b3, bytes) else json.dumps(b3).encode())
        d["returns"] = dict(gen)
        if "ecr_withheld" in d:
            d["ecr_withheld"] = dict(d["ecr_withheld"].most_common(5))
        if os.listdir(ecr_dir):
            p = subprocess.run([sys.executable, "-I", os.path.join(HERE, "..", "verify_ecr.py"), os.path.join(out, f"dataset_{per}.json"),
                                os.path.join(out, "locations.json"), ecr_dir], capture_output=True, text=True)
            lines = p.stdout.splitlines()
            d["verify_ecr"] = {"exit": p.returncode, "pass": sum(1 for x in lines if x.startswith("PASS")), "fail": sum(1 for x in lines if x.startswith("FAIL")),
                               "first_fail": next((cat(x) for x in lines if x.startswith("FAIL")), "")}
            if p.returncode != 0:
                failures.append(f"verify_ecr {alias} {per}: {d['verify_ecr']}")
        else:
            d["verify_ecr"] = "no ECR file"
    return rep


def run_batch(cl, alias, batch):
    """Several files of one month merged through an intake batch (salary
    register + attendance register): multi-file merge and attendance codes."""
    out, bid = {"files": []}, ""
    for f in batch["files"]:
        fields = {"sheet": f["sheet"]}
        if bid:
            fields["batch_id"] = bid
        c, j, _ = cl.upload(os.path.join(PACK, alias, f["file"]), fields)
        if c != 201:
            out["files"].append({"file": f["file"], "upload": c, "error": cat(j)})
            return out
        bid = j["batch_id"]
        cols = j["columns"]
        headers = [x["header"] for x in cols]
        m = {x["header"]: x["target"] for x in cols if x["status"] in ("proposed", "unused")}
        for t, hs in (f.get("sum") or {}).items():
            for h in hs:
                if h in headers:
                    m[h] = t
        for h, t in (f.get("overrides") or {}).items():
            if h in headers:
                if t and t not in (f.get("sum") or {}):
                    for k in [k for k, v in m.items() if v == t]:
                        m[k] = ""
                m[h] = t
        for k in [k for k, v in m.items() if v == "period"]:
            m[k] = ""
        c, j2, _ = cl.req("PATCH", f"/mapping/uploads/{j['id']}", {"data_type": f["data_type"], "mappings": m, "defaults": {"period": batch["period"]},
                                                                  "transforms": f.get("transforms") or {}})
        out["files"].append({"file": f["file"], "upload": 201, "detected": j.get("detected_data_type"), "draft": c,
                             "draft_error": dict(collections.Counter(cat(x["message"]) for x in j2.get("errors", [])).most_common(5)) if c != 200 and isinstance(j2, dict) else None})
    c, j, dt = cl.req("POST", f"/mapping/batches/{bid}/convert", {"name": alias + " batch", "waive": ["accident"], "dry_run": True})
    out["dry_run"] = c
    if c != 200:
        out["dry_run_errors"] = dict(collections.Counter(cat(x["message"]) for x in (j.get("errors", []) if isinstance(j, dict) else [])).most_common(8))
    c, j, dt = cl.req("POST", f"/mapping/batches/{bid}/convert", {"name": alias + " batch", "waive": ["accident"]})
    out.update(convert=c, secs=dt)
    if c == 201:
        out["dataset"], out["summary"] = j["dataset"]["id"], j.get("summary")
        c, ds, _ = cl.req("GET", f"/datasets/{out['dataset']}")
        codes = collections.Counter()
        days = 0
        for mrec in ds.get("months", []):
            for v in (mrec.get("attendance") or {}).values() if isinstance(mrec.get("attendance"), dict) else (mrec.get("attendance") or []):
                codes[str(v)] += 1
                days += 1
        out["attendance_codes"] = dict(codes.most_common(12))
        out["attendance_cells"] = days
    else:
        out["errors"] = dict(collections.Counter(cat(x["message"]) for x in (j.get("errors", []) if isinstance(j, dict) else [])).most_common(8)) or cat(j)
    return out


def reconcile(zbytes, emps, bundle, locs):
    """Rendered XLSX registers: every employee code that appears is one of the
    dataset's, and the codes across a wage-register-like file cover the dataset."""
    import openpyxl
    z = zipfile.ZipFile(io.BytesIO(zbytes))
    files = [n for n in z.namelist() if n.endswith(".xlsx")]
    seen, foreign = set(), 0
    code_re = re.compile(r"^C\d[A-Z0-9]{3,}$")
    for n in files:
        wb = openpyxl.load_workbook(io.BytesIO(z.read(n)), read_only=True, data_only=True)
        for ws in wb.worksheets:
            for row in ws.iter_rows(values_only=True):
                for v in row:
                    if isinstance(v, str) and code_re.match(v.strip()):
                        (seen.add(v.strip()) if v.strip() in emps else None)
                        foreign += v.strip() not in emps
    pdfs = [n for n in z.namelist() if n.endswith(".pdf")]
    return {"xlsx": len(files), "pdf": len(pdfs), "employees_in_outputs": len(seen), "employees_in_dataset": len(emps), "unknown_codes": foreign}


for plan in manifest["plans"]:
    try:
        res["clients"][plan["client"]] = run_plan(plan)
    except Exception as ex:  # keep the other clients running; report the crash
        res["clients"][plan["client"]] = {"crash": f"{type(ex).__name__}: {ex}"}
        failures.append(f"{plan['client']}: {type(ex).__name__}: {ex}")
res["failures"] = failures
json.dump(res, open(os.path.join(OUT, "results.json"), "w"), indent=1)
print(f"intake {sum(r['as_expected'] for r in res['intake'])}/{len(res['intake'])} as expected; {len(failures)} failure(s)")
for f in failures:
    print("FAIL", f[:400])
sys.exit(1 if failures else 0)
