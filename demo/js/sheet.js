// Sheet interactions. The page reads fine without this file: every drawing is static SVG
// showing one state, and every number is a plain link. This adds the pickers and steps.
import { loadSet, bindAll, bindEl, lookup, isMeasured, fmt, describe } from "./loader.js";

const reduced = matchMedia("(prefers-reduced-motion: reduce)");

// Verdict class -> band in Section A-A. downstream and unknown have no band.
const VERDICT_BAND = {
  in_app: "app", cpu_sched: "runtime", cpu_throttle: "runtime",
  dns: "socket", conntrack: "conntrack", network: "network",
};

async function main() {
  let set, loaded = {};
  try {
    set = await loadSet();
    ({ loaded } = await bindAll(set));
  } catch (e) {
    const stamp = document.querySelector("[data-stamp]");
    if (stamp) {
      stamp.dataset.state = "error";
      stamp.firstChild.textContent = "Results not loaded ";
      stamp.querySelector("span").textContent = `${e.message}. Values stay [X]. Serve the folder over HTTP (make demo-serve).`;
    }
  }
  initSection(loaded.a02);
  initFloorPlan();
  initSchedule(loaded);
}

/* ---------- A-02: fault picker moves the redline cloud ---------- */

function initSection(file) {
  const svg = document.querySelector("[data-section]");
  if (!svg) return;
  const cloud = svg.querySelector("#cloud");
  const triText = cloud.querySelector(".tri-t");
  const picks = [...document.querySelectorAll(".pick[data-fault]")];
  const notes = [...document.querySelectorAll("[data-fault-note]")];
  const bandY = (name) => {
    const r = svg.querySelector(`[data-band="${name}"]`);
    return r ? Number(r.getAttribute("y")) : null;
  };

  function select(fault, { focus = false } = {}) {
    const btn = picks.find((b) => b.dataset.fault === fault);
    picks.forEach((b) => b.setAttribute("aria-pressed", String(b === btn)));
    notes.forEach((n) => { n.hidden = n.dataset.faultNote !== fault; });

    const f = file && lookup(file.json, `faults.${fault}`);
    const measured = f?.span?.verdict && f.span.verdict !== "[X]" ? f.span.verdict : null;
    const verdict = measured || btn.dataset.expected || null;
    const band = VERDICT_BAND[verdict];
    const y = band ? bandY(band) : null;

    if (y === null) {
      cloud.style.opacity = "0";
    } else {
      cloud.style.opacity = "1";
      cloud.style.transform = `translate(32px, ${y - 4}px)`;
      triText.textContent = btn.dataset.rev;
    }
    svg.querySelector("[data-cloud-basis]").textContent = measured
      ? `CLOUD AT THE VERDICT: ${measured}`
      : "FIXTURE: CLOUD AT THE EXPECTED LAYER, NOT A VERDICT";
    svg.querySelectorAll("[data-src-tpl]").forEach((el) => {
      el.dataset.src = el.dataset.srcTpl.replace("{fault}", fault);
      bindEl(el, file);
    });
    scaleWaterfall(svg, file, fault);
    if (focus) btn.focus();
  }

  picks.forEach((b, i) => {
    b.addEventListener("click", () => select(b.dataset.fault));
    b.addEventListener("keydown", (e) => {
      const d = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0;
      if (!d) return;
      e.preventDefault();
      const next = picks[(i + d + picks.length) % picks.length];
      select(next.dataset.fault, { focus: true });
    });
  });

  // First placement is not a step: no motion on load.
  const start = picks.find((b) => b.getAttribute("aria-pressed") === "true") || picks[0];
  cloud.style.transition = "none";
  select(start.dataset.fault);
  cloud.getBoundingClientRect();
  requestAnimationFrame(() => { cloud.style.transition = ""; });
}

// Draw the time-per-layer chain to scale when every part is measured; otherwise keep NTS.
const X0 = 600, CHAIN = 360;

function scaleWaterfall(svg, file, fault) {
  const segs = [...svg.querySelectorAll("[data-seg]")];
  const exts = [...svg.querySelectorAll("[data-ext]")];
  const span = file && lookup(file.json, `faults.${fault}.span`);
  const parts = segs.map((g) => g.dataset.seg === "remainder" ? span?.remainder_ms : span?.layers_ms?.[g.dataset.seg]);
  const num = (p) => (p && typeof p === "object" ? p.value : p);
  const total = parts.every(isMeasured) ? parts.reduce((a, b) => a + num(b), 0) : 0;
  const widths = total > 0 ? parts.map((p) => (num(p) / total) * CHAIN) : parts.map(() => CHAIN / parts.length);

  let x = X0;
  const bounds = [x];
  segs.forEach((g, i) => {
    const line = g.querySelector("line.dim");
    line.setAttribute("x1", x);
    line.setAttribute("x2", x + widths[i]);
    g.querySelector("text").setAttribute("x", x + widths[i] / 2);
    x += widths[i];
    bounds.push(x);
  });
  exts.forEach((l) => {
    const bx = bounds[Number(l.dataset.ext)];
    l.setAttribute("x1", bx);
    l.setAttribute("x2", bx);
  });

  const label = total > 0 ? `To scale · 1 unit = ${fmt(total / CHAIN, { digits: 2 })} ms` : "NTS";
  svg.querySelector("[data-scale]").textContent = label;
  document.querySelectorAll('[data-tb="scale"]').forEach((el) => { el.textContent = label; });
  const vs = document.querySelector("[data-view-scale]");
  if (vs) vs.textContent = total > 0 ? `${label} · cut shown on A-01` : "NTS until real spans load · cut shown on A-01";
}

/* ---------- A-04: step through t = 0, 30, 60 s ---------- */

function initFloorPlan() {
  const svg = document.querySelector("[data-floorplan]");
  if (!svg) return;
  const buttons = [...document.querySelectorAll(".steps button[data-to]")];
  const notes = [...document.querySelectorAll("[data-step-note]")];
  const live = document.querySelector("[data-step-live]");

  function go(step, { focus = false } = {}) {
    svg.dataset.step = step;
    buttons.forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.to === step)));
    notes.forEach((n) => { n.hidden = n.dataset.stepNote !== step; });
    if (live) live.textContent = `Showing t = ${step} s`;
    if (focus) buttons.find((b) => b.dataset.to === step)?.focus();
  }

  buttons.forEach((b, i) => {
    b.addEventListener("click", () => go(b.dataset.to));
    b.addEventListener("keydown", (e) => {
      const d = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
      if (!d) return;
      e.preventDefault();
      go(buttons[Math.min(buttons.length - 1, Math.max(0, i + d))].dataset.to, { focus: true });
    });
  });
  go(svg.dataset.step || "30");
}

/* ---------- A-05: any cell opens its file, commit and command ---------- */

function initSchedule(loaded) {
  const callout = document.querySelector("[data-callout]");
  if (!callout) return;
  const put = (k, v) => { callout.querySelector(`[data-c="${k}"]`).textContent = v; };

  document.querySelectorAll(".schedule a.v").forEach((a) => {
    a.addEventListener("click", (e) => {
      if (e.metaKey || e.ctrlKey || e.shiftKey) return;
      const file = loaded[a.dataset.key];
      if (!file) return;
      e.preventDefault();
      const j = file.json;
      put("value", a.textContent);
      put("file", file.name);
      put("path", a.dataset.path);
      put("commit", describe("commit", j.commit));
      put("command", fmt(j.command));
      put("n", fmt(j.n));
      put("hardware", `${describe("hardware", j.hardware)} · kernel ${describe("kernel", j.kernel)}`);
      const open = callout.querySelector("[data-c-open]");
      open.href = a.href;
      callout.querySelector(".empty")?.remove();
      callout.querySelector("dl").hidden = false;
      document.querySelectorAll(".schedule td.is-picked").forEach((td) => td.classList.remove("is-picked"));
      a.closest("td")?.classList.add("is-picked");
    });
  });
}

main();
