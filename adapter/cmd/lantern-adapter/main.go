// Command lantern-adapter serves pods/lantern_pressure to the HPA. It
// scrapes the Lantern agents' Prometheus endpoints, runs each pod's sample
// through the Pressure signal (adapter/pkg/signal, Grady's core) and serves
// the result through the custom metrics API.
package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/component-base/logs"
	"k8s.io/component-base/metrics/legacyregistry"
	"k8s.io/klog/v2"
	"sigs.k8s.io/custom-metrics-apiserver/pkg/apiserver/metrics"
	basecmd "sigs.k8s.io/custom-metrics-apiserver/pkg/cmd"

	"github.com/gradyta/lantern/adapter/pkg/provider"
	"github.com/gradyta/lantern/adapter/pkg/scrape"
	"github.com/gradyta/lantern/adapter/pkg/signal"
)

// Adapter adds Lantern's flags to the custom-metrics-apiserver base.
type Adapter struct {
	basecmd.AdapterBase

	AgentNamespace string
	AgentSelector  string
	MetricsPort    int
	MetricsPath    string
	ScrapeInterval time.Duration
	ScrapeTimeout  time.Duration
	StaleAfter     time.Duration
}

func main() {
	logs.InitLogs()
	defer logs.FlushLogs()

	a := &Adapter{}
	a.Name = "lantern-adapter"
	// Defaults are placeholders, not measured numbers.
	a.Flags().StringVar(&a.AgentNamespace, "agent-namespace", "lantern", "namespace of the Lantern agent DaemonSet")
	a.Flags().StringVar(&a.AgentSelector, "agent-selector", "app.kubernetes.io/name=lantern,app.kubernetes.io/component=agent", "label selector for agent pods")
	a.Flags().IntVar(&a.MetricsPort, "agent-metrics-port", 9464, "agent Prometheus port")
	a.Flags().StringVar(&a.MetricsPath, "agent-metrics-path", "/metrics", "agent Prometheus path")
	a.Flags().DurationVar(&a.ScrapeInterval, "scrape-interval", 5*time.Second, "how often to scrape every agent")
	a.Flags().DurationVar(&a.ScrapeTimeout, "scrape-timeout", 2*time.Second, "timeout for one scrape")
	a.Flags().DurationVar(&a.StaleAfter, "stale-after", 30*time.Second, "drop a pod's value when older than this")
	logs.AddFlags(a.Flags())
	if err := a.Flags().Parse(os.Args); err != nil {
		klog.Fatalf("parse flags: %v", err)
	}

	cfg, err := a.ClientConfig()
	if err != nil {
		klog.Fatalf("client config: %v", err)
	}
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		klog.Fatalf("clientset: %v", err)
	}

	ctx := context.Background()
	factory := informers.NewSharedInformerFactory(client, 10*time.Minute)
	podLister := factory.Core().V1().Pods().Lister()
	factory.Start(ctx.Done())
	factory.WaitForCacheSync(ctx.Done())

	store := scrape.NewStore(a.StaleAfter)
	poller := &scrape.Poller{
		List:     a.agentLister(client),
		HTTP:     &http.Client{Timeout: a.ScrapeTimeout},
		Signal:   signal.New(),
		Store:    store,
		Interval: a.ScrapeInterval,
	}
	go poller.Run(ctx)

	a.WithCustomMetrics(provider.New(store, podLister))
	if err := metrics.RegisterMetrics(legacyregistry.Register); err != nil {
		klog.Fatalf("register metrics: %v", err)
	}
	if err := a.Run(ctx); err != nil {
		klog.Fatalf("run adapter: %v", err)
	}
}

// agentLister lists running agent pods and returns their metrics URLs.
func (a *Adapter) agentLister(client kubernetes.Interface) scrape.Lister {
	return func(ctx context.Context) ([]scrape.Target, error) {
		pods, err := client.CoreV1().Pods(a.AgentNamespace).List(ctx, metav1.ListOptions{LabelSelector: a.AgentSelector})
		if err != nil {
			return nil, err
		}
		var out []scrape.Target
		for _, p := range pods.Items {
			if p.Status.Phase != v1.PodRunning || p.Status.PodIP == "" {
				continue
			}
			out = append(out, scrape.Target{
				Node: p.Spec.NodeName,
				URL:  "http://" + net.JoinHostPort(p.Status.PodIP, strconv.Itoa(a.MetricsPort)) + a.MetricsPath,
			})
		}
		return out, nil
	}
}
