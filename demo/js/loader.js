// Loads result files named in results.json and fills every [data-src] on the page.
//
// Binding syntax, in the HTML (no code change when real files replace fixtures):
//   data-src="<key>#<json.path>"   key from results.json "files", path into that JSON
//   data-unit=" ms"                optional suffix for numbers
//   data-digits="1"                optional decimals for numbers
// The element (or its closest <a>) becomes a link to the result file.
// Swapping fixtures for real runs: point results.json "base" at bench/results/<date>-<commit>/.

const PLACEHOLDER = "[X]";

export function lookup(obj, path) {
  if (!path) return obj;
  return path.split(".").reduce((o, k) => (o == null ? undefined : o[k]), obj);
}

export function isMeasured(v) {
  v = scalar(v);
  return typeof v === "number" && Number.isFinite(v);
}

// bench/schema/result.schema.json "estimate" objects ({value, unit, n, ci}) read as their value.
function scalar(v) {
  return v && typeof v === "object" && !Array.isArray(v) && "value" in v ? v.value : v;
}

// Top-level run fields are objects in WS-F's schema; say them in one line.
export function describe(field, v) {
  if (!v || typeof v !== "object") return fmt(v);
  switch (field) {
    case "commit": return `${v.sha ?? PLACEHOLDER}${v.dirty ? " (dirty)" : ""}`;
    case "hardware": return [v.cpu_model, v.logical_cpus && `${v.logical_cpus} CPUs`, v.arch, v.virtualization].filter(Boolean).join(", ");
    case "kernel": return [v.release, v.btf === false && "no BTF", v.psi === false && "no PSI"].filter(Boolean).join(", ");
    case "cpu_pinning": return v.method ?? PLACEHOLDER;
    default: return JSON.stringify(v);
  }
}

export function fmt(v, { unit = "", digits } = {}) {
  if (v && typeof v === "object" && "value" in v) {
    unit = v.unit ? ` ${v.unit}` : unit;
    v = v.value;
  }
  if (v === null || v === undefined || v === "" || v === PLACEHOLDER) return PLACEHOLDER;
  if (Array.isArray(v)) return v.length ? v.map(String).join(", ") : "none";
  if (typeof v === "number") {
    if (!Number.isFinite(v)) return PLACEHOLDER;
    const d = digits !== undefined ? Number(digits) : Math.abs(v) >= 100 ? 0 : Math.abs(v) >= 10 ? 1 : 2;
    return v.toLocaleString("en-US", { minimumFractionDigits: d, maximumFractionDigits: d }) + unit;
  }
  return String(v);
}

async function sha256(buf) {
  if (!globalThis.crypto?.subtle) return null;
  const h = await crypto.subtle.digest("SHA-256", buf);
  return [...new Uint8Array(h)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

export async function loadSet(manifestUrl = document.documentElement.dataset.manifest || "results.json") {
  const res = await fetch(manifestUrl, { cache: "no-cache" });
  if (!res.ok) throw new Error(`${manifestUrl}: HTTP ${res.status}`);
  const manifest = await res.json();
  const base = new URL(manifest.base, new URL(manifestUrl, location.href));
  const cache = new Map();

  function get(key) {
    if (!cache.has(key)) {
      const name = manifest.files?.[key];
      if (!name) return Promise.reject(new Error(`results.json has no file for "${key}"`));
      const url = new URL(name, base).href;
      cache.set(key, (async () => {
        const r = await fetch(url, { cache: "no-cache" });
        if (!r.ok) throw new Error(`${name}: HTTP ${r.status}`);
        const buf = await r.arrayBuffer();
        const json = JSON.parse(new TextDecoder().decode(buf));
        return { key, name, url, json, sha256: await sha256(buf), fixture: json.fixture === true || manifest.fixture === true };
      })());
    }
    return cache.get(key);
  }

  return { manifest, base: base.href, get };
}

// Fill every bound element. Returns the files that loaded, by key.
export async function bindAll(set, root = document) {
  const els = [...root.querySelectorAll("[data-src]")];
  const keys = [...new Set(els.map((el) => el.dataset.src.split("#")[0]))];
  const tb = root.querySelector("[data-tb-src]");
  if (tb) keys.push(tb.dataset.tbSrc);

  const loaded = {};
  const errors = [];
  await Promise.all([...new Set(keys)].map(async (k) => {
    try { loaded[k] = await set.get(k); } catch (e) { errors.push(e.message); }
  }));

  for (const el of els) bindEl(el, loaded[el.dataset.src.split("#")[0]]);

  if (tb) fillTitleBlock(tb, loaded[tb.dataset.tbSrc], set.manifest);
  setStamp(root, set.manifest, errors);
  return { loaded, errors };
}

// Fill one bound element from an already loaded file.
export function bindEl(el, file) {
  if (!file) return;
  const path = el.dataset.src.split("#")[1];
  const v = lookup(file.json, path);
  el.textContent = fmt(v, { unit: el.dataset.unit || "", digits: el.dataset.digits });
  const link = el.closest("a");
  if (link) {
    link.setAttribute("href", `${file.url}#${path}`);
    link.setAttribute("title", `${file.fixture ? "FIXTURE · " : ""}${file.name} · ${path}`);
    link.dataset.key = file.key;
    link.dataset.path = path;
  }
  el.toggleAttribute("data-fixture", file.fixture);
}

function fillTitleBlock(tb, file, manifest) {
  if (!file) return;
  const j = file.json;
  const put = (k, v) => tb.querySelectorAll(`[data-tb="${k}"]`).forEach((el) => { el.textContent = v; });
  put("commit", describe("commit", j.commit));
  put("hardware", describe("hardware", j.hardware));
  put("kernel", describe("kernel", j.kernel));
  put("pinning", describe("cpu_pinning", j.cpu_pinning));
  put("n", fmt(j.n));
  put("command", fmt(j.command));
  put("data", `${file.name} · sha256 ${file.sha256 ? file.sha256.slice(0, 12) : PLACEHOLDER}`);
  tb.querySelectorAll('a[data-tb-link]').forEach((a) => a.setAttribute("href", file.url));
  if (manifest.fixture || file.fixture) tb.setAttribute("data-fixture", "");
}

function setStamp(root, manifest, errors) {
  const stamp = root.querySelector("[data-stamp]");
  if (!stamp) return;
  const detail = stamp.querySelector("span");
  if (errors.length) {
    stamp.dataset.state = "error";
    stamp.firstChild.textContent = "Results not loaded ";
    detail.textContent = `${errors[0]}. Values stay [X]. Serve the folder over HTTP (make demo-serve).`;
  } else if (manifest.fixture) {
    stamp.dataset.state = "fixture";
    stamp.firstChild.textContent = "Preliminary: fixture data ";
    detail.textContent = "Every value is [X]. Nothing on this sheet is measured yet.";
  } else {
    stamp.dataset.state = "issued";
    stamp.firstChild.textContent = `Issued: ${manifest.label} `;
    detail.textContent = `Values from ${manifest.base}. Each one links to its file.`;
  }
}
