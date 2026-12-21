package agentmetrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const page = `# HELP lantern_node_cpu_pressure_some_avg10 Node CPU PSI some avg10.
# TYPE lantern_node_cpu_pressure_some_avg10 gauge
lantern_node_cpu_pressure_some_avg10{node="kind-worker"} 12.5
# TYPE lantern_pod_cpu_pressure_some_avg10 gauge
lantern_pod_cpu_pressure_some_avg10{namespace="app",pod="api-0",pod_uid="u1"} 3
`

func TestScrapeAndNodeValues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()

	fams, err := Scrape(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	got := NodeValues(fams, NodeCPUSomeAvg10, "fallback")
	if len(got) != 1 || got["kind-worker"] != 12.5 {
		t.Fatalf("got %v, want map[kind-worker:12.5]", got)
	}
	if v := NodeValues(fams, "missing_metric", "n"); len(v) != 0 {
		t.Fatalf("missing metric gave %v", v)
	}
}

func TestNodeValuesFallbackNode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("lantern_node_cpu_pressure_some_avg10 4\n"))
	}))
	defer srv.Close()
	fams, err := Scrape(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got := NodeValues(fams, NodeCPUSomeAvg10, "n1"); got["n1"] != 4 {
		t.Fatalf("got %v, want map[n1:4]", got)
	}
}

func TestScrapeBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	if _, err := Scrape(context.Background(), srv.Client(), srv.URL); err == nil {
		t.Fatal("want an error on 503")
	}
}
