// Package lanternpressure is an out-of-tree kube-scheduler Score plugin. It
// reads node CPU PSI from the Lantern agents and asks pressurescore.Score
// (Grady's core) to rank nodes. It runs in a second scheduler profile,
// "lantern-scheduler", so the default scheduler is untouched.
package lanternpressure

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	corelisters "k8s.io/client-go/listers/core/v1"
	"k8s.io/klog/v2"
	fwk "k8s.io/kube-scheduler/framework"
	frameworkruntime "k8s.io/kubernetes/pkg/scheduler/framework/runtime"

	"github.com/gradyta/lantern/scheduler/pkg/agentmetrics"
	"github.com/gradyta/lantern/scheduler/pkg/pressurescore"
)

// Name is the plugin name used in KubeSchedulerConfiguration.
const Name = "LanternPressure"

// Args are the plugin's pluginConfig args. Zero fields take defaults.
type Args struct {
	// AgentNamespace is where the Lantern agent DaemonSet runs.
	AgentNamespace string `json:"agentNamespace"`
	// AgentSelector selects agent pods.
	AgentSelector string `json:"agentSelector"`
	// MetricsPort and MetricsPath locate the agent's Prometheus endpoint.
	MetricsPort int    `json:"metricsPort"`
	MetricsPath string `json:"metricsPath"`
	// ScrapeInterval is how often node PSI is refreshed.
	ScrapeInterval metav1.Duration `json:"scrapeInterval"`
	// ScrapeTimeout bounds one scrape.
	ScrapeTimeout metav1.Duration `json:"scrapeTimeout"`
	// LatencyCriticalLabel marks latency-critical pods (value "true").
	LatencyCriticalLabel string `json:"latencyCriticalLabel"`
}

// Defaults are placeholders, not measured numbers.
func defaultArgs() Args {
	return Args{
		AgentNamespace:       "lantern",
		AgentSelector:        "app.kubernetes.io/name=lantern,app.kubernetes.io/component=agent",
		MetricsPort:          9464,
		MetricsPath:          "/metrics",
		ScrapeInterval:       metav1.Duration{Duration: 5 * time.Second},
		ScrapeTimeout:        metav1.Duration{Duration: time.Second},
		LatencyCriticalLabel: "lantern.io/latency-critical",
	}
}

// Plugin implements fwk.ScorePlugin.
type Plugin struct {
	args     Args
	selector labels.Selector
	pods     corelisters.PodLister
	http     *http.Client

	mu  sync.RWMutex
	psi map[string]sample
	now func() time.Time
}

type sample struct {
	value float64
	at    time.Time
}

// Plugin does not implement fwk.SignPlugin on purpose: its score depends on
// live PSI and on the pods already on each node, so cached results from
// opportunistic batching (KEP-5598) could be stale. The scheduler turns
// batching off for this profile only.
var _ fwk.ScorePlugin = (*Plugin)(nil)

// New builds the plugin and starts the PSI poller. It matches
// frameworkruntime.PluginFactory.
func New(ctx context.Context, obj runtime.Object, h fwk.Handle) (fwk.Plugin, error) {
	args, err := parseArgs(obj)
	if err != nil {
		return nil, err
	}
	p, err := newPlugin(args)
	if err != nil {
		return nil, err
	}
	p.pods = h.SharedInformerFactory().Core().V1().Pods().Lister()
	go p.poll(ctx)
	return p, nil
}

// parseArgs applies pluginConfig args over the defaults.
func parseArgs(obj runtime.Object) (Args, error) {
	args := defaultArgs()
	if obj != nil {
		if err := frameworkruntime.DecodeInto(obj, &args); err != nil {
			return args, fmt.Errorf("%s args: %w", Name, err)
		}
	}
	return args, nil
}

func newPlugin(args Args) (*Plugin, error) {
	sel, err := labels.Parse(args.AgentSelector)
	if err != nil {
		return nil, fmt.Errorf("%s agentSelector: %w", Name, err)
	}
	if args.ScrapeInterval.Duration <= 0 || args.ScrapeTimeout.Duration <= 0 || args.MetricsPort <= 0 {
		return nil, fmt.Errorf("%s: scrapeInterval, scrapeTimeout and metricsPort must be positive", Name)
	}
	return &Plugin{
		args:     args,
		selector: sel,
		http:     &http.Client{Timeout: args.ScrapeTimeout.Duration},
		psi:      map[string]sample{},
		now:      time.Now,
	}, nil
}

// Name implements fwk.Plugin.
func (p *Plugin) Name() string { return Name }

// Score implements fwk.ScorePlugin.
func (p *Plugin) Score(_ context.Context, _ fwk.CycleState, pod *v1.Pod, nodeInfo fwk.NodeInfo) (int64, *fwk.Status) {
	node := nodeInfo.Node()
	if node == nil {
		return 0, fwk.NewStatus(fwk.Error, "node not found")
	}
	in := p.input(pod, nodeInfo)
	s := pressurescore.Score(in)
	return min(max(s, fwk.MinNodeScore), fwk.MaxNodeScore), nil
}

// ScoreExtensions implements fwk.ScorePlugin. No normalization yet.
func (p *Plugin) ScoreExtensions() fwk.ScoreExtensions { return nil }

func (p *Plugin) input(pod *v1.Pod, nodeInfo fwk.NodeInfo) pressurescore.Input {
	name := nodeInfo.Node().Name
	in := pressurescore.Input{
		Node:                 name,
		PodIsLatencyCritical: p.latencyCritical(pod),
	}
	p.mu.RLock()
	s, ok := p.psi[name]
	p.mu.RUnlock()
	if ok {
		in.PSIKnown = true
		in.CPUSomeAvg10 = s.value
		in.PSIAge = p.now().Sub(s.at)
	}
	for _, pi := range nodeInfo.GetPods() {
		if other := pi.GetPod(); other.UID != pod.UID && p.latencyCritical(other) {
			in.LatencyCriticalPods++
		}
	}
	return in
}

func (p *Plugin) latencyCritical(pod *v1.Pod) bool {
	return pod != nil && pod.Labels[p.args.LatencyCriticalLabel] == "true"
}

func (p *Plugin) poll(ctx context.Context) {
	t := time.NewTicker(p.args.ScrapeInterval.Duration)
	defer t.Stop()
	for {
		p.scrapeOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// scrapeOnce scrapes every running agent pod and updates the PSI cache.
// A failed scrape keeps the last value; its age tells Score how stale it is.
func (p *Plugin) scrapeOnce(ctx context.Context) {
	// List across namespaces and filter: the scheduler's pod informer has
	// no namespace index.
	agents, err := p.pods.List(p.selector)
	if err != nil {
		klog.FromContext(ctx).V(2).Info("list agent pods", "err", err)
		return
	}
	var wg sync.WaitGroup
	for _, a := range agents {
		if a.Namespace != p.args.AgentNamespace || a.Status.Phase != v1.PodRunning || a.Status.PodIP == "" {
			continue
		}
		wg.Add(1)
		go func(a *v1.Pod) {
			defer wg.Done()
			p.scrapeAgent(ctx, a.Status.PodIP, a.Spec.NodeName)
		}(a)
	}
	wg.Wait()
}

func (p *Plugin) scrapeAgent(ctx context.Context, ip, node string) {
	url := "http://" + net.JoinHostPort(ip, strconv.Itoa(p.args.MetricsPort)) + p.args.MetricsPath
	fams, err := agentmetrics.Scrape(ctx, p.http, url)
	if err != nil {
		klog.FromContext(ctx).V(2).Info("scrape agent", "node", node, "err", err)
		return
	}
	vals := agentmetrics.NodeValues(fams, agentmetrics.NodeCPUSomeAvg10, node)
	now := p.now()
	p.mu.Lock()
	for n, v := range vals {
		p.psi[n] = sample{value: v, at: now}
	}
	p.mu.Unlock()
}
