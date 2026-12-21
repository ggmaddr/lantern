package lanternprocessor

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/collector/component/componenttest"
	"go.opentelemetry.io/collector/consumer/consumertest"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/processor/processortest"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/gradyta/lantern/collector/processor/lanternprocessor/evidence"
	"github.com/gradyta/lantern/collector/processor/lanternprocessor/verdict"
)

const testNode = "kind-worker"

var t0 = time.Unix(1_700_000_000, 0)

// fakeAgent is a stand-in for a node agent's evidence API.
type fakeAgent struct {
	*httptest.Server
	mu    sync.Mutex
	calls []map[string]string
	delay time.Duration
	body  []byte
	code  int
}

func newFakeAgent(t *testing.T) *fakeAgent {
	t.Helper()
	body, err := os.ReadFile("testdata/evidence.json")
	if err != nil {
		t.Fatal(err)
	}
	a := &fakeAgent{body: body, code: http.StatusOK}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		a.mu.Lock()
		a.calls = append(a.calls, map[string]string{
			"path": r.URL.Path, "pod_uid": q.Get("pod_uid"), "peer": q.Get("peer"),
			"from": q.Get("from"), "to": q.Get("to"),
		})
		delay, code, body := a.delay, a.code, a.body
		a.mu.Unlock()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write(body)
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *fakeAgent) callCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.calls)
}

// spanSpec describes one span in a test trace.
type spanSpec struct {
	name     string
	id       byte
	parent   byte
	start    time.Duration
	duration time.Duration
	attrs    map[string]string
}

func makeTraces(node, pod string, specs ...spanSpec) ptrace.Traces {
	td := ptrace.NewTraces()
	rs := td.ResourceSpans().AppendEmpty()
	if node != "" {
		rs.Resource().Attributes().PutStr("k8s.node.name", node)
	}
	if pod != "" {
		rs.Resource().Attributes().PutStr("k8s.pod.uid", pod)
	}
	spans := rs.ScopeSpans().AppendEmpty().Spans()
	for _, sp := range specs {
		s := spans.AppendEmpty()
		s.SetName(sp.name)
		s.SetTraceID(pcommon.TraceID{1})
		s.SetSpanID(pcommon.SpanID{sp.id})
		if sp.parent != 0 {
			s.SetParentSpanID(pcommon.SpanID{sp.parent})
		}
		s.SetStartTimestamp(pcommon.NewTimestampFromTime(t0.Add(sp.start)))
		s.SetEndTimestamp(pcommon.NewTimestampFromTime(t0.Add(sp.start + sp.duration)))
		for k, v := range sp.attrs {
			s.Attributes().PutStr(k, v)
		}
	}
	return td
}

type harness struct {
	proc *lanternProcessor
	sink *consumertest.TracesSink
	tel  *componenttest.Telemetry
	run  func(ptrace.Traces) ptrace.Traces
}

func newHarness(t *testing.T, mutate func(*Config)) *harness {
	t.Helper()
	cfg := createDefaultConfig()
	mutate(cfg)
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	tel := componenttest.NewTelemetry()
	t.Cleanup(func() { _ = tel.Shutdown(context.Background()) })
	set := processortest.NewNopSettings(componentType)
	set.TelemetrySettings = tel.NewTelemetrySettings()

	lp, err := newLanternProcessor(set, cfg)
	if err != nil {
		t.Fatal(err)
	}
	sink := new(consumertest.TracesSink)
	h := &harness{proc: lp, sink: sink, tel: tel}

	// Also build it through the factory, so the wiring is exercised.
	tp, err := NewFactory().CreateTraces(context.Background(), set, cfg, sink)
	if err != nil {
		t.Fatal(err)
	}
	if err := tp.Start(context.Background(), componenttest.NewNopHost()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	h.run = func(td ptrace.Traces) ptrace.Traces {
		t.Helper()
		sink.Reset()
		if err := tp.ConsumeTraces(context.Background(), td); err != nil {
			t.Fatal(err)
		}
		got := sink.AllTraces()
		if len(got) != 1 {
			t.Fatalf("want 1 batch passed through, got %d", len(got))
		}
		return got[0]
	}
	return h
}

func spanByName(t *testing.T, td ptrace.Traces, name string) ptrace.Span {
	t.Helper()
	rss := td.ResourceSpans()
	for i := 0; i < rss.Len(); i++ {
		sss := rss.At(i).ScopeSpans()
		for j := 0; j < sss.Len(); j++ {
			spans := sss.At(j).Spans()
			for k := 0; k < spans.Len(); k++ {
				if spans.At(k).Name() == name {
					return spans.At(k)
				}
			}
		}
	}
	t.Fatalf("span %q not found", name)
	return ptrace.Span{}
}

func attrStr(t *testing.T, s ptrace.Span, key string) string {
	t.Helper()
	v, ok := s.Attributes().Get(key)
	if !ok {
		t.Fatalf("span %q has no attribute %q; has %v", s.Name(), key, s.Attributes().AsRaw())
	}
	return v.AsString()
}

func TestSlowSpanGetsVerdictAndEvidence(t *testing.T) {
	agent := newFakeAgent(t)
	h := newHarness(t, func(c *Config) {
		c.AgentEndpoints = map[string]string{testNode: agent.URL}
		c.SlowThreshold = 100 * time.Millisecond
		c.WindowPadding = 10 * time.Millisecond
	})
	td := makeTraces(testNode, "pod-1",
		spanSpec{name: "slow", id: 1, duration: 300 * time.Millisecond,
			attrs: map[string]string{"server.address": "store", "server.port": "8080"}},
		spanSpec{name: "fast", id: 2, parent: 1, start: 10 * time.Millisecond, duration: 5 * time.Millisecond},
	)
	out := h.run(td)

	slow := spanByName(t, out, "slow")
	if got := attrStr(t, slow, AttrVerdict); got != string(verdict.Unknown) {
		t.Errorf("verdict = %q, want unknown (stub)", got)
	}
	if got := attrStr(t, slow, AttrAgentOutcome); got != "ok" {
		t.Errorf("outcome = %q, want ok", got)
	}
	for _, k := range []string{
		"lantern.evidence.tcp.retransmits", "lantern.evidence.cpu.runq_wait_us_total",
		"lantern.evidence.psi.cpu_some_avg10", "lantern.evidence.conntrack.drops",
		"lantern.evidence.dns.latency_us_max", AttrCoverage, AttrLossy, AttrAgentQueryMs,
	} {
		attrStr(t, slow, k)
	}
	if got := attrStr(t, slow, "lantern.evidence.tcp.retransmits"); got != "3" {
		t.Errorf("tcp.retransmits = %s, want 3", got)
	}
	if got := attrStr(t, slow, "lantern.evidence.dns.latency_us_max"); got != "5000" {
		t.Errorf("dns.latency_us_max = %s, want 5000", got)
	}
	if n := slow.Events().Len(); n != 3 {
		t.Errorf("span events = %d, want 3 (1 tcp peer + 2 dns)", n)
	}

	fast := spanByName(t, out, "fast")
	if _, ok := fast.Attributes().Get(AttrVerdict); ok {
		t.Errorf("fast span should not get a verdict")
	}

	if agent.callCount() != 1 {
		t.Fatalf("agent calls = %d, want 1", agent.callCount())
	}
	call := agent.calls[0]
	if call["path"] != "/evidence" || call["pod_uid"] != "pod-1" || call["peer"] != "store:8080" {
		t.Errorf("unexpected query %v", call)
	}
	wantFrom := t0.Add(-10 * time.Millisecond).UnixNano()
	wantTo := t0.Add(310 * time.Millisecond).UnixNano()
	if call["from"] != strconv.FormatInt(wantFrom, 10) || call["to"] != strconv.FormatInt(wantTo, 10) {
		t.Errorf("window = [%s, %s], want [%d, %d]", call["from"], call["to"], wantFrom, wantTo)
	}
}

func TestDecideGetsSpanAndChildren(t *testing.T) {
	agent := newFakeAgent(t)
	h := newHarness(t, func(c *Config) { c.AgentEndpoints = map[string]string{testNode: agent.URL} })

	var got verdict.Span
	var gotEv *evidence.Response
	h.proc.decide = func(s verdict.Span, ev *evidence.Response) verdict.Verdict {
		if s.Name == "parent" {
			got, gotEv = s, ev
		}
		return verdict.Verdict{Kind: verdict.Downstream, Confidence: 0.75, RunnerUp: verdict.Network, Drivers: []string{"child"}}
	}
	td := makeTraces(testNode, "pod-1",
		spanSpec{name: "parent", id: 1, duration: 400 * time.Millisecond},
		spanSpec{name: "child", id: 2, parent: 1, start: 20 * time.Millisecond, duration: 350 * time.Millisecond},
	)
	if _, err := h.proc.processTraces(context.Background(), td); err != nil {
		t.Fatal(err)
	}
	if got.Name != "parent" || got.Node != testNode || got.PodUID != "pod-1" || got.Duration() != 400*time.Millisecond {
		t.Errorf("unexpected span input %+v", got)
	}
	if len(got.Children) != 1 || got.Children[0].Name != "child" {
		t.Errorf("children = %+v, want [child]", got.Children)
	}
	if gotEv == nil || gotEv.TCP == nil || gotEv.TCP.Retransmits != 3 {
		t.Errorf("evidence not passed through: %+v", gotEv)
	}
	parent := spanByName(t, td, "parent")
	if attrStr(t, parent, AttrVerdict) != "downstream" || attrStr(t, parent, AttrRunnerUp) != "network" ||
		attrStr(t, parent, AttrConfidence) != "0.75" {
		t.Errorf("verdict attributes not written: %v", parent.Attributes().AsRaw())
	}
}

func TestAgentTimeoutGivesUnknownWithoutBlocking(t *testing.T) {
	agent := newFakeAgent(t)
	agent.delay = 5 * time.Second
	h := newHarness(t, func(c *Config) {
		c.AgentEndpoints = map[string]string{testNode: agent.URL}
		c.Timeout = 50 * time.Millisecond
	})
	called := false
	h.proc.decide = func(verdict.Span, *evidence.Response) verdict.Verdict {
		called = true
		return verdict.Verdict{Kind: verdict.Network}
	}
	td := makeTraces(testNode, "pod-1", spanSpec{name: "slow", id: 1, duration: time.Second})

	start := time.Now()
	if _, err := h.proc.processTraces(context.Background(), td); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("processor blocked for %v with a 50ms timeout", took)
	}
	s := spanByName(t, td, "slow")
	if attrStr(t, s, AttrVerdict) != "unknown" || attrStr(t, s, AttrAgentOutcome) != "timeout" {
		t.Errorf("got %v, want verdict=unknown outcome=timeout", s.Attributes().AsRaw())
	}
	if called {
		t.Error("decide must not run without evidence")
	}
	if _, ok := s.Attributes().Get(AttrCoverage); ok {
		t.Error("coverage must be absent when the agent gave nothing")
	}
}

func TestAgentDownGivesUnknown(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()

	h := newHarness(t, func(c *Config) {
		c.AgentEndpoints = map[string]string{testNode: "http://" + addr}
		c.Timeout = 500 * time.Millisecond
	})
	td := makeTraces(testNode, "pod-1", spanSpec{name: "slow", id: 1, duration: time.Second})
	out := h.run(td)
	s := spanByName(t, out, "slow")
	if attrStr(t, s, AttrVerdict) != "unknown" || attrStr(t, s, AttrAgentOutcome) != "error" {
		t.Errorf("got %v, want verdict=unknown outcome=error", s.Attributes().AsRaw())
	}
}

func TestAgentBadStatusAndBody(t *testing.T) {
	for _, tc := range []struct {
		name    string
		code    int
		body    string
		outcome string
	}{
		{"500", http.StatusInternalServerError, "oops", "bad_status"},
		{"garbage", http.StatusOK, "{not json", "bad_body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := newFakeAgent(t)
			agent.code, agent.body = tc.code, []byte(tc.body)
			h := newHarness(t, func(c *Config) { c.AgentEndpoints = map[string]string{testNode: agent.URL} })
			s := spanByName(t, h.run(makeTraces(testNode, "pod-1", spanSpec{name: "slow", id: 1, duration: time.Second})), "slow")
			if attrStr(t, s, AttrVerdict) != "unknown" || attrStr(t, s, AttrAgentOutcome) != tc.outcome {
				t.Errorf("got %v", s.Attributes().AsRaw())
			}
		})
	}
}

func TestMissingNodeOrPodSkipsQuery(t *testing.T) {
	agent := newFakeAgent(t)
	h := newHarness(t, func(c *Config) { c.AgentEndpoints = map[string]string{testNode: agent.URL} })
	for _, tc := range []struct{ node, pod string }{{"", "pod-1"}, {testNode, ""}} {
		s := spanByName(t, h.run(makeTraces(tc.node, tc.pod, spanSpec{name: "slow", id: 1, duration: time.Second})), "slow")
		if attrStr(t, s, AttrVerdict) != "unknown" || attrStr(t, s, AttrAgentOutcome) != "no_endpoint" {
			t.Errorf("node=%q pod=%q: got %v", tc.node, tc.pod, s.Attributes().AsRaw())
		}
		if _, ok := s.Attributes().Get(AttrAgentQueryMs); ok {
			t.Error("no query was made, so no query time")
		}
	}
	if agent.callCount() != 0 {
		t.Errorf("agent called %d times, want 0", agent.callCount())
	}
}

func TestQueryTimeMetric(t *testing.T) {
	agent := newFakeAgent(t)
	h := newHarness(t, func(c *Config) { c.AgentEndpoints = map[string]string{testNode: agent.URL} })
	if _, err := h.proc.processTraces(context.Background(),
		makeTraces(testNode, "pod-1", spanSpec{name: "slow", id: 1, duration: time.Second})); err != nil {
		t.Fatal(err)
	}
	m, err := h.tel.GetMetric(AttrAgentQueryMs)
	if err != nil {
		t.Fatal(err)
	}
	hist, ok := m.Data.(metricdata.Histogram[float64])
	if !ok || len(hist.DataPoints) == 0 {
		t.Fatalf("want a float64 histogram, got %T", m.Data)
	}
	var count uint64
	for _, dp := range hist.DataPoints {
		count += dp.Count
	}
	if count != 1 {
		t.Errorf("histogram count = %d, want 1", count)
	}
}

func TestConcurrencyIsBounded(t *testing.T) {
	var mu sync.Mutex
	inFlight, peak := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		inFlight++
		peak = max(peak, inFlight)
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		inFlight--
		mu.Unlock()
		_, _ = w.Write([]byte(`{"coverage":[]}`))
	}))
	t.Cleanup(srv.Close)
	h := newHarness(t, func(c *Config) {
		c.AgentEndpoints = map[string]string{testNode: srv.URL}
		c.MaxConcurrency = 2
	})
	var specs []spanSpec
	for i := 1; i <= 8; i++ {
		specs = append(specs, spanSpec{name: strconv.Itoa(i), id: byte(i), duration: time.Second})
	}
	if _, err := h.proc.processTraces(context.Background(), makeTraces(testNode, "pod-1", specs...)); err != nil {
		t.Fatal(err)
	}
	if peak > 2 {
		t.Errorf("peak in-flight queries = %d, want <= 2", peak)
	}
}
