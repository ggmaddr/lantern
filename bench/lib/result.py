#!/usr/bin/env python3
"""Write and validate bench result files.

Usage:
  result.py write --experiment e5 --title "Overhead" --n 10 \\
      --metrics metrics.json [--load load.json] [--pin app=2-3 ...] \\
      [--limit "text" ...] [--input raw.hlog ...] [--status ok] \\
      [--command "make bench-e5"] [--duration-s 612.4] [--notes "..."] \\
      [--out-root bench/results] [--force]
  result.py validate FILE [FILE ...]

`write` adds the hardware, kernel and cpu_pinning blocks (bench/lib/hwinfo.py),
the date and the git commit, validates against
bench/schema/result.schema.json, and writes
  <out-root>/<YYYY-MM-DD>-<short sha>/<experiment>.json
It refuses to overwrite an existing file unless --force: a second run on the
same day and commit should go to a new commit or be an explicit re-run.

Exit codes: 0 ok, 1 invalid or refused.
Needs the bench venv (make bench-deps) for `jsonschema`.
"""
import argparse
import datetime as dt
import hashlib
import json
import os
import shlex
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
BENCH = os.path.dirname(HERE)
LANTERN = os.path.dirname(BENCH)
SCHEMA = os.path.join(BENCH, "schema", "result.schema.json")
sys.path.insert(0, HERE)

import hwinfo  # noqa: E402

try:
    import jsonschema
except ImportError:
    sys.exit("result.py: package 'jsonschema' missing. Run: make bench-deps")


def git(*args):
    try:
        out = subprocess.run(["git", "-C", LANTERN, *args], capture_output=True, text=True, timeout=10)
    except OSError:
        return None
    return out.stdout.strip() if out.returncode == 0 else None


def commit_info():
    sha = git("rev-parse", "HEAD") or "unknown"
    status = git("status", "--porcelain", "--", ".")
    dirty = True if status is None else bool(status)
    return {"sha": sha, "dirty": dirty}


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def rel(path):
    p = os.path.abspath(path)
    return os.path.relpath(p, LANTERN) if p.startswith(LANTERN + os.sep) else p


def load_json(path):
    with open(path) as f:
        return json.load(f)


def validator():
    schema = load_json(SCHEMA)
    cls = jsonschema.validators.validator_for(schema)
    cls.check_schema(schema)
    return cls(schema, format_checker=cls.FORMAT_CHECKER)


def errors(doc):
    v = validator()
    out = []
    for e in sorted(v.iter_errors(doc), key=lambda e: list(e.absolute_path)):
        where = "/".join(str(p) for p in e.absolute_path) or "(top)"
        out.append(f"{where}: {e.message}")
    return out


def cmd_write(a):
    info = hwinfo.collect(hwinfo.parse_pins(a.pin))
    now = dt.datetime.now(dt.timezone.utc)
    commit = commit_info()
    doc = {
        "schema_version": 1,
        "experiment": a.experiment,
        "title": a.title,
        "status": a.status,
        "date": now.isoformat(timespec="seconds"),
        "commit": commit,
        "command": a.command or os.environ.get("BENCH_COMMAND") or " ".join(shlex.quote(x) for x in sys.argv),
        "n": a.n,
        **info,
        "limits": a.limit or [],
        "metrics": load_json(a.metrics),
    }
    if a.duration_s is not None:
        doc["duration_s"] = a.duration_s
    if a.load:
        doc["load"] = load_json(a.load)
    if a.input:
        doc["inputs"] = [{"path": rel(p), "sha256": sha256(p)} for p in a.input]
    if a.notes:
        doc["notes"] = a.notes

    errs = errors(doc)
    if errs:
        print("result.py: result does not match the schema, nothing written:", file=sys.stderr)
        for e in errs:
            print("  " + e, file=sys.stderr)
        return 1

    short = commit["sha"][:7] if commit["sha"] != "unknown" else "unknown"
    run_dir = os.path.join(a.out_root, f"{now.date().isoformat()}-{short}")
    path = os.path.join(run_dir, f"{a.experiment}.json")
    if os.path.exists(path) and not a.force:
        print(f"result.py: {path} exists; pass --force to replace it", file=sys.stderr)
        return 1
    os.makedirs(run_dir, exist_ok=True)
    with open(path, "w") as f:
        json.dump(doc, f, indent=2)
        f.write("\n")
    print(path)
    return 0


def cmd_validate(a):
    bad = 0
    for path in a.files:
        try:
            errs = errors(load_json(path))
        except (OSError, json.JSONDecodeError) as e:
            errs = [str(e)]
        if errs:
            bad += 1
            print(f"INVALID {path}")
            for e in errs:
                print("  " + e)
        else:
            print(f"ok      {path}")
    return 1 if bad else 0


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    w = sub.add_parser("write")
    w.add_argument("--experiment", required=True)
    w.add_argument("--title", required=True)
    w.add_argument("--n", type=int, required=True)
    w.add_argument("--metrics", required=True, help="JSON file with the metrics object")
    w.add_argument("--load", help="JSON file with the load block")
    w.add_argument("--pin", action="append", help="role=cpulist, repeatable")
    w.add_argument("--limit", action="append", help="one honest limit, repeatable")
    w.add_argument("--input", action="append", help="raw input file, repeatable")
    w.add_argument("--status", default="ok", choices=["ok", "partial", "failed"])
    w.add_argument("--command")
    w.add_argument("--duration-s", type=float)
    w.add_argument("--notes")
    w.add_argument("--out-root", default=os.path.join(BENCH, "results"))
    w.add_argument("--force", action="store_true")
    v = sub.add_parser("validate")
    v.add_argument("files", nargs="+")
    a = ap.parse_args()
    sys.exit(cmd_write(a) if a.cmd == "write" else cmd_validate(a))


if __name__ == "__main__":
    main()
