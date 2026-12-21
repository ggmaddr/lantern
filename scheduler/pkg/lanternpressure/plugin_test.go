package lanternpressure

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	corelisters "k8s.io/client-go/listers/core/v1"
	"k8s.io/client-go/tools/cache"
	fwk "k8s.io/kube-scheduler/framework"
	"k8s.io/kubernetes/pkg/scheduler/framework"

	"github.com/gradyta/lantern/scheduler/pkg/pressurescore"
)

func pod(name, node string, latencyCritical bool) *v1.Pod {
	p := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "app", UID: types.UID(name), Labels: map[string]string{}},
		Spec:       v1.PodSpec{NodeName: node},
	}
	if latencyCritical {
		p.Labels["lantern.io/latency-critical"] = "true"
	}
	return p
}

func nodeInfo(name string, pods ...*v1.Pod) *framework.NodeInfo {
	ni := framework.NewNodeInfo(pods...)
	ni.SetNode(&v1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}})
	return ni
}

func TestMaxScoreMatchesFramework(t *testing.T) {
	if pressurescore.MaxScore != fwk.MaxNodeScore {
		t.Fatalf("pressurescore.MaxScore = %d, framework MaxNodeScore = %d", pressurescore.MaxScore, fwk.MaxNodeScore)
	}
}

func TestParseArgs(t *testing.T) {
	a, err := parseArgs(nil)
	if err != nil || a.AgentNamespace != "lantern" || a.ScrapeInterval.Duration != 5*time.Second {
		t.Fatalf("defaults: %+v, %v", a, err)
	}
	raw := &runtime.Unknown{Raw: []byte(`{"agentNamespace":"obs","metricsPort":9999,"scrapeInterval":"2s"}`), ContentType: runtime.ContentTypeJSON}
	a, err = parseArgs(raw)
	if err != nil {
		t.Fatal(err)
	}
	if a.AgentNamespace != "obs" || a.MetricsPort != 9999 || a.ScrapeInterval.Duration != 2*time.Second || a.MetricsPath != "/metrics" {
		t.Fatalf("got %+v", a)
	}
	if _, err := newPlugin(Args{AgentSelector: "a=b"}); err == nil {
		t.Fatal("zero intervals must be rejected")
	}
}

func TestScoreBuildsInputAndReturnsStub(t *testing.T) {
	p, err := newPlugin(defaultArgs())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0)
	p.now = func() time.Time { return now }
	p.psi["n1"] = sample{value: 42, at: now.Add(-3 * time.Second)}

	incoming := pod("incoming", "", true)
	ni := nodeInfo("n1", pod("a", "n1", true), pod("b", "n1", false), pod("c", "n1", true))

	in := p.input(incoming, ni)
	want := pressurescore.Input{
		Node: "n1", CPUSomeAvg10: 42, PSIKnown: true, PSIAge: 3 * time.Second,
		LatencyCriticalPods: 2, PodIsLatencyCritical: true,
	}
	if in != want {
		t.Fatalf("input = %+v, want %+v", in, want)
	}

	got, st := p.Score(context.Background(), nil, incoming, ni)
	if !st.IsSuccess() {
		t.Fatal(st)
	}
	if got != pressurescore.Neutral {
		t.Fatalf("Score = %d, want the stub's %d", got, pressurescore.Neutral)
	}

	unknown := p.input(incoming, nodeInfo("n2"))
	if unknown.PSIKnown {
		t.Fatalf("n2 has no sample, got %+v", unknown)
	}
}

func TestScrapeOnceFillsCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/metrics" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("lantern_node_cpu_pressure_some_avg10{node=\"n1\"} 7.25\n"))
	}))
	defer srv.Close()
	host, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	args := defaultArgs()
	args.MetricsPort = port
	p, err := newPlugin(args)
	if err != nil {
		t.Fatal(err)
	}
	idx := cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{})
	agent := pod("agent-n1", "n1", false)
	agent.Namespace = "lantern"
	agent.Labels["app.kubernetes.io/name"] = "lantern"
	agent.Labels["app.kubernetes.io/component"] = "agent"
	agent.Status = v1.PodStatus{Phase: v1.PodRunning, PodIP: host}
	pending := pod("agent-n2", "n2", false)
	pending.Namespace = "lantern"
	pending.Labels["app.kubernetes.io/name"] = "lantern"
	pending.Labels["app.kubernetes.io/component"] = "agent"
	pending.Status = v1.PodStatus{Phase: v1.PodPending}
	for _, o := range []*v1.Pod{agent, pending} {
		if err := idx.Add(o); err != nil {
			t.Fatal(err)
		}
	}
	p.pods = corelisters.NewPodLister(idx)

	p.scrapeOnce(context.Background())
	if s, ok := p.psi["n1"]; !ok || s.value != 7.25 {
		t.Fatalf("cache = %v, want n1=7.25", p.psi)
	}
	if _, ok := p.psi["n2"]; ok {
		t.Fatal("pending agent must not be scraped")
	}
}
