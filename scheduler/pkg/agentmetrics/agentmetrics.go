// Package agentmetrics scrapes a Lantern agent's Prometheus endpoint and
// reads the node-level PSI gauge named in DESIGN.md section 6.
package agentmetrics

import (
	"context"
	"fmt"
	"io"
	"net/http"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

// NodeCPUSomeAvg10 is the agent's node CPU PSI gauge (percent 0-100).
const NodeCPUSomeAvg10 = "lantern_node_cpu_pressure_some_avg10"

// maxBody caps how much of a /metrics response is read.
const maxBody = 8 << 20

// Scrape fetches url and returns the parsed metric families.
func Scrape(ctx context.Context, c *http.Client, url string) (map[string]*dto.MetricFamily, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/plain")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("scrape %s: status %d", url, resp.StatusCode)
	}
	p := expfmt.NewTextParser(model.UTF8Validation)
	return p.TextToMetricFamilies(io.LimitReader(resp.Body, maxBody))
}

// NodeValues returns node -> value for a gauge with a "node" label.
// Samples without the label are filed under fallbackNode.
func NodeValues(families map[string]*dto.MetricFamily, name, fallbackNode string) map[string]float64 {
	out := map[string]float64{}
	mf, ok := families[name]
	if !ok {
		return out
	}
	for _, m := range mf.GetMetric() {
		node := fallbackNode
		for _, l := range m.GetLabel() {
			if l.GetName() == "node" && l.GetValue() != "" {
				node = l.GetValue()
			}
		}
		if node == "" {
			continue
		}
		switch {
		case m.GetGauge() != nil:
			out[node] = m.GetGauge().GetValue()
		case m.GetUntyped() != nil:
			out[node] = m.GetUntyped().GetValue()
		}
	}
	return out
}
