// Writes the FIXTURE result files the demo shell reads until real runs exist.
// Every metric is the string "[X]". Nothing here is measured.
// Run: node demo/fixtures/make-fixtures.mjs
import { writeFileSync, mkdirSync, rmSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const out = join(here, "run-FIXTURE");
rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });

const X = "[X]";
const FAULTS = ["loss", "delay", "dns", "conntrack", "throttle", "neighbour", "compute", "control"];
const VERDICTS = ["in_app", "cpu_sched", "cpu_throttle", "dns", "conntrack", "network", "downstream", "unknown"];
const LAYERS = ["app", "runtime", "socket", "tcp", "qdisc", "conntrack", "nic", "network"];

// The verdict each injected fault should get (the diagonal of E1). A design fact, not a result.
const EXPECTED = {
  loss: "network", delay: "network", dns: "dns", conntrack: "conntrack",
  throttle: "cpu_throttle", neighbour: "cpu_sched", compute: "in_app", control: null,
};

const obj = (keys, f) => Object.fromEntries(keys.map((k) => [k, f(k)]));

const head = (experiment, title, command) => ({
  fixture: true,
  note: "FIXTURE: shape only. Every value is [X]. Nothing here was measured.",
  experiment,
  title,
  date: "FIXTURE",
  commit: "FIXTURE",
  hardware: X,
  kernel: X,
  cpu_pinning: X,
  n: X,
  command,
  trace_file: "FIXTURE",
});

const evidence = () => ({
  pod_uid: "FIXTURE",
  node: "FIXTURE",
  window_start_ns: X,
  window_end_ns: X,
  tcp: { retransmits: X, rto_events: X, syn_retries: X, srtt_us_max: X, peers: [] },
  dns: [{ qname_hash: "FIXTURE", latency_us: X, rcode: X }],
  conntrack: { drops: X, insert_failed: X },
  cpu: { runq_wait_us_total: X, runq_wait_us_p99: X, throttled_us: X, nr_throttled: X },
  psi: { cpu_some_avg10: X, cpu_full_avg10: X, memory_some_avg10: X, io_some_avg10: X },
  coverage: X,
});

const files = {
  "e1.json": {
    ...head("E1", "Attribution accuracy", "make bench-attribution"),
    metrics: {
      confusion: obj(FAULTS, () => obj(VERDICTS, () => X)),
      recall: obj(FAULTS, () => X),
      precision: obj(VERDICTS, () => X),
      baselines: { majority: X, simple_rule: X, per_service_correlation: X },
    },
  },
  "e2.json": {
    ...head("E2", "Two faults at once", "FIXTURE (target named by WS-F)"),
    metrics: {
      loss_neighbour: { verdict: X, runner_up: X, confidence: X, runs: X, both_named: X },
      dns_throttle: { verdict: X, runner_up: X, confidence: X, runs: X, both_named: X },
    },
  },
  "e3.json": {
    ...head("E3", "No kernel signal (compute)", "FIXTURE (target named by WS-F)"),
    metrics: { compute: { verdict: X, named_in_app_pct: X, runs: X } },
  },
  "e5.json": {
    ...head("E5", "Overhead", "FIXTURE (target named by WS-F)"),
    metrics: {
      load_rps: X,
      arms: obj(["agent_off", "probes_only", "sched_probes_off", "full"], () => ({
        p50_us: X, p99_us: X, p999_us: X, agent_cpu_pct: X, agent_rss_mib: X, ring_drops_per_min: X,
      })),
    },
  },
  "e7.json": {
    ...head("E7", "Pressure, four arms", "FIXTURE (target named by WS-F)"),
    metrics: {
      slo_ms: X,
      arms: obj(["cpu_hpa", "psi_hpa", "psi_placement", "both"], () => ({
        p99_ms: X, slo_violation_min: X, replica_min: X, flaps: X,
      })),
    },
  },
  "e10.json": {
    ...head("E10", "Honest negative: L3 cache thrash", "FIXTURE (target named by WS-F)"),
    metrics: { psi_cpu_some_change: X, victim_p99_change_pct: X, runs: X },
  },
  "a02-replay.json": {
    ...head("A-02", "Slow span per fault, replayed", "FIXTURE (replay of E1 traces)"),
    layers: LAYERS,
    faults: obj(FAULTS, (f) => ({
      expected_verdict: EXPECTED[f],
      span: {
        trace_id: "FIXTURE",
        duration_ms: X,
        layers_ms: obj(LAYERS, () => X),
        remainder_ms: X,
        verdict: X,
        confidence: X,
        runner_up: X,
        evidence: evidence(),
      },
    })),
  },
  "a04-replay.json": {
    ...head("A-04", "Noisy neighbour, CPU-% HPA vs PSI HPA", "FIXTURE (replay of E7 run)"),
    slo_ms: X,
    arms: obj(["cpu_hpa", "psi_hpa"], () => ({
      steps: obj(["0", "30", "60"], () => ({
        replicas: X,
        p99_ms: X,
        nodes: { "node-a": { psi_cpu_some_avg10: X }, "node-b": { psi_cpu_some_avg10: X } },
      })),
    })),
  },
};

for (const [name, body] of Object.entries(files)) {
  writeFileSync(join(out, name), JSON.stringify(body, null, 2) + "\n");
}
console.log(`wrote ${Object.keys(files).length} fixture files to ${out}`);
