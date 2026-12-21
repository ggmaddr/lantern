#!/usr/bin/env python3
"""List numbers in docs and the demo that are not linked to a result file.

Called by bench/check-numbers.sh. Stdlib only.

What counts as a result claim (flagged unless linked):
  - a number with a unit: 12 ms, 3.5%, 40 µs, 2 MiB, 900 req/s, 1.8x ...
  - a number after a comparison sign: <= 5, ~ 30, ≥ 2 ...
  - n = 30
  With --strict, every number outside the skipped spots below.

Never flagged:
  - text inside `code spans` and fenced code blocks (commands, config, field names);
  - names with digits in them: E1, M5, p99, A-01, v1.36, x86_64, arm64, cgroup v2;
  - dates and years (2026-12-20, 2023);
  - the [X] placeholder;
  - lines with the marker  <!-- num-ok: reason -->  (say why);
  - lines matched by a regex in bench/check-numbers.allow.

What counts as linked:
  the same line names a path under bench/results/ that ends in .json and that
  file exists. A link to a missing file is reported as its own problem.

In demo/ only .html, .htm, .md and .svg text is read; <script> and <style>
blocks and tag attributes are skipped (except bench/results/ paths, which count
as links). .js, .css and fixture .json files are not scanned.

Exit code: 0 if nothing is flagged, 1 otherwise.
"""
import argparse
import os
import re
import sys

UNITS = (
    r"%|percent|ns|µs|us|ms|s|sec|secs|seconds?|min|mins|minutes?|h|hours?"
    r"|x|×|KiB|MiB|GiB|KB|MB|GB|kB|B|bytes?"
    r"|req/s|rps|qps|ops/s|events/s|spans/s|pps|Mbps|Gbps|cores?|CPUs?"
)
NUM = r"\d+(?:[.,]\d+)*"
UNIT_RE = re.compile(r"(?<![\w.\-/])(" + NUM + r")\s?(?:" + UNITS + r")(?![\w])")
CMP_RE = re.compile(r"(?:≤|≥|<=|>=|~|≈|<|>)\s?(" + NUM + r")(?![\w])")
N_RE = re.compile(r"\bn\s?=\s?(" + NUM + r")(?![\w])")
ANY_RE = re.compile(r"(?<![\w.\-/])(" + NUM + r")(?![\w.\-/]*\w)")

DATE_RE = re.compile(r"\b(19|20)\d\d(-\d\d(-\d\d)?)?\b")
CODE_SPAN_RE = re.compile(r"`[^`]*`")
COMMENT_RE = re.compile(r"<!--.*?-->")
RESULT_PATH_RE = re.compile(r"bench/results/[\w./\-]+?\.json")
OK_MARK_RE = re.compile(r"<!--\s*num-ok:\s*\S")
TAG_RE = re.compile(r"<[^>]*>")

TEXT_EXT = {".md", ".markdown", ".txt"}
HTML_EXT = {".html", ".htm", ".svg"}


def load_allow(path):
    pats = []
    if path and os.path.exists(path):
        with open(path) as f:
            for line in f:
                line = line.strip()
                if line and not line.startswith("#"):
                    pats.append(re.compile(line))
    return pats


def iter_files(target):
    if os.path.isfile(target):
        yield target
        return
    for root, dirs, files in os.walk(target):
        dirs[:] = [d for d in dirs if d not in ("node_modules", ".git", "fixtures", "vendor")]
        for name in sorted(files):
            ext = os.path.splitext(name)[1].lower()
            if ext in TEXT_EXT or ext in HTML_EXT:
                yield os.path.join(root, name)


def clean_lines(path):
    """Yield (lineno, raw_line, text_to_scan)."""
    ext = os.path.splitext(path)[1].lower()
    html = ext in HTML_EXT
    in_fence = False
    in_block = None
    with open(path, encoding="utf-8", errors="replace") as f:
        for i, raw in enumerate(f, 1):
            line = raw.rstrip("\n")
            if html:
                low = line.lower()
                if in_block:
                    if f"</{in_block}" in low:
                        in_block = None
                    yield i, line, ""
                    continue
                for tag in ("script", "style"):
                    if f"<{tag}" in low and f"</{tag}" not in low:
                        in_block = tag
                text = re.sub(r"<(script|style)\b.*?</\1>", " ", line, flags=re.I)
                text = TAG_RE.sub(" ", text)
            else:
                if line.lstrip().startswith(("```", "~~~")):
                    in_fence = not in_fence
                    yield i, line, ""
                    continue
                if in_fence:
                    yield i, line, ""
                    continue
                text = line
            text = COMMENT_RE.sub(" ", text)
            text = CODE_SPAN_RE.sub(" ", text)
            text = text.replace("[X]", " ")
            text = DATE_RE.sub(" ", text)
            text = re.sub(r"\]\([^)]*\)", "]", text)
            text = re.sub(r"^\s*#{1,6}\s+[\d.]+\s", " ", text)
            text = re.sub(r"^\s*\d+\.\s", " ", text)
            text = re.sub(r"^\s*\|?\s*\d+\s*\|", " |", text)
            yield i, line, text


def numbers(text, strict):
    found = []
    for rx in (UNIT_RE, CMP_RE, N_RE) + ((ANY_RE,) if strict else ()):
        for m in rx.finditer(text):
            found.append((m.start(), m.group(0).strip()))
    seen, out = set(), []
    for pos, tok in sorted(found):
        if not any(abs(pos - p) < 3 for p in seen):
            seen.add(pos)
            out.append(tok)
    return out


def scan(paths, lantern_dir, allow, strict):
    problems = []
    for target in paths:
        if not os.path.exists(target):
            continue
        for path in iter_files(target):
            relpath = os.path.relpath(path, lantern_dir)
            for i, raw, text in clean_lines(path):
                if OK_MARK_RE.search(raw) or any(p.search(raw) for p in allow):
                    continue
                links = RESULT_PATH_RE.findall(raw)
                missing = [l for l in links if not os.path.exists(os.path.join(lantern_dir, l))]
                for l in missing:
                    problems.append((relpath, i, "missing-file", l, raw.strip()))
                if links and not missing:
                    continue
                for tok in numbers(text, strict):
                    problems.append((relpath, i, "unlinked", tok, raw.strip()))
    return problems


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("paths", nargs="*", help="files or folders, relative to lantern/")
    ap.add_argument("--lantern-dir", required=True)
    ap.add_argument("--allow", help="file of regexes; matching lines are skipped")
    ap.add_argument("--strict", action="store_true", help="flag every number, not only unit/comparison ones")
    a = ap.parse_args()
    paths = [os.path.join(a.lantern_dir, p) for p in (a.paths or ["README.md", "DESIGN.md", "demo"])]
    probs = scan(paths, a.lantern_dir, load_allow(a.allow), a.strict)
    for relpath, line, kind, tok, raw in probs:
        snippet = raw if len(raw) <= 110 else raw[:107] + "..."
        print(f"{relpath}:{line}: {kind}: {tok}    | {snippet}")
    scanned = ", ".join(os.path.relpath(p, a.lantern_dir) for p in paths if os.path.exists(p))
    print(f"check-numbers: {len(probs)} flagged in {scanned or 'nothing (no paths exist)'}", file=sys.stderr)
    sys.exit(1 if probs else 0)


if __name__ == "__main__":
    main()
