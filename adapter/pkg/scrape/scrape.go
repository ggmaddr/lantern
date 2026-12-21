// Package scrape polls the Lantern agents' Prometheus endpoints, feeds each
// pod's PSI sample to the signal (Grady's core) and keeps the latest
// Pressure value per pod for the metrics provider.
package scrape

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"k8s.io/klog/v2"

	"github.com/gradyta/lantern/adapter/pkg/signal"
)

// Per-pod agent metrics (DESIGN.md section 6).
const (
	MetricCPUSomeAvg10      = "lantern_pod_cpu_pressure_some_avg10"
	MetricCPUFullAvg10      = "lantern_pod_cpu_pressure_full_avg10"
	MetricThrottledUsec     = "lantern_pod_cpu_throttled_usec_total"
	MetricNrThrottled       = "lantern_pod_cpu_nr_throttled_total"
	maxBody             int = 8 << 20
)

// Target is one agent's metrics URL.
type Target struct {
	Node string
	URL  string
}

// Lister returns the agents to scrape now.
type Lister func(ctx context.Context) ([]Target, error)

// Value is the Pressure value served for one pod.
type Value struct {
	Pressure float64
	At       time.Time
}

// Store holds the latest Value per pod key ("namespace/name").
type Store struct {
	mu         sync.RWMutex
	vals       map[string]Value
	staleAfter time.Duration
	now        func() time.Time
}

// NewStore returns a Store whose values expire after staleAfter.
func NewStore(staleAfter time.Duration) *Store {
	return &Store{vals: map[string]Value{}, staleAfter: staleAfter, now: time.Now}
}

// Get returns the fresh value for namespace/name.
func (s *Store) Get(namespace, name string) (Value, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.vals[namespace+"/"+name]
	if !ok || s.now().Sub(v.At) > s.staleAfter {
		return Value{}, false
	}
	return v, true
}

func (s *Store) set(key string, v Value) {
	s.mu.Lock()
	s.vals[key] = v
	s.mu.Unlock()
}

// expire deletes stale entries and returns their keys.
func (s *Store) expire() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var gone []string
	for k, v := range s.vals {
		if s.now().Sub(v.At) > s.staleAfter {
			gone = append(gone, k)
			delete(s.vals, k)
		}
	}
	return gone
}

// Poller scrapes agents on an interval.
type Poller struct {
	List     Lister
	HTTP     *http.Client
	Signal   *signal.Signal
	Store    *Store
	Interval time.Duration
}

// Run scrapes until ctx is done.
func (p *Poller) Run(ctx context.Context) {
	t := time.NewTicker(p.Interval)
	defer t.Stop()
	for {
		p.Once(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Once does one scrape round. Scrapes run in parallel; the signal is
// updated from this goroutine only, in pod-key order.
func (p *Poller) Once(ctx context.Context) {
	log := klog.FromContext(ctx)
	targets, err := p.List(ctx)
	if err != nil {
		log.Error(err, "list agents")
		return
	}
	results := make([]map[string]signal.Sample, len(targets))
	var wg sync.WaitGroup
	for i, tg := range targets {
		wg.Add(1)
		go func(i int, tg Target) {
			defer wg.Done()
			samples, err := scrapeAgent(ctx, p.HTTP, tg.URL)
			if err != nil {
				log.V(2).Info("scrape agent", "node", tg.Node, "err", err)
				return
			}
			results[i] = samples
		}(i, tg)
	}
	wg.Wait()

	now := p.Store.now()
	for _, samples := range results {
		keys := make([]string, 0, len(samples))
		for k := range samples {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			in := samples[k]
			in.At = now
			p.Store.set(k, Value{Pressure: p.Signal.Update(k, in), At: now})
		}
	}
	for _, k := range p.Store.expire() {
		p.Signal.Forget(k)
	}
}

func scrapeAgent(ctx context.Context, c *http.Client, url string) (map[string]signal.Sample, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("scrape %s: status %d", url, resp.StatusCode)
	}
	parser := expfmt.NewTextParser(model.UTF8Validation)
	fams, err := parser.TextToMetricFamilies(io.LimitReader(resp.Body, int64(maxBody)))
	if err != nil {
		return nil, err
	}
	return PodSamples(fams), nil
}

// PodSamples groups the per-pod metrics by "namespace/pod". Pods without
// the CPU "some" gauge are left out.
func PodSamples(fams map[string]*dto.MetricFamily) map[string]signal.Sample {
	out := map[string]signal.Sample{}
	each := func(name string, set func(*signal.Sample, float64)) {
		mf, ok := fams[name]
		if !ok {
			return
		}
		for _, m := range mf.GetMetric() {
			var ns, pod string
			for _, l := range m.GetLabel() {
				switch l.GetName() {
				case "namespace":
					ns = l.GetValue()
				case "pod":
					pod = l.GetValue()
				}
			}
			if ns == "" || pod == "" {
				continue
			}
			key := ns + "/" + pod
			if _, ok := out[key]; !ok && name != MetricCPUSomeAvg10 {
				continue
			}
			s := out[key]
			set(&s, value(m))
			out[key] = s
		}
	}
	each(MetricCPUSomeAvg10, func(s *signal.Sample, v float64) { s.CPUSomeAvg10 = v })
	each(MetricCPUFullAvg10, func(s *signal.Sample, v float64) { s.CPUFullAvg10 = v })
	each(MetricThrottledUsec, func(s *signal.Sample, v float64) { s.CPUThrottledUsecTotal = v })
	each(MetricNrThrottled, func(s *signal.Sample, v float64) { s.CPUNrThrottledTotal = v })
	return out
}

func value(m *dto.Metric) float64 {
	switch {
	case m.GetGauge() != nil:
		return m.GetGauge().GetValue()
	case m.GetCounter() != nil:
		return m.GetCounter().GetValue()
	case m.GetUntyped() != nil:
		return m.GetUntyped().GetValue()
	}
	return 0
}
