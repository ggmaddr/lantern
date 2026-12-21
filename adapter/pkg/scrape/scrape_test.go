package scrape

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gradyta/lantern/adapter/pkg/signal"
)

const agentPage = `# TYPE lantern_pod_cpu_pressure_some_avg10 gauge
lantern_pod_cpu_pressure_some_avg10{namespace="app",pod="api-0",pod_uid="u1"} 12.5
lantern_pod_cpu_pressure_some_avg10{namespace="app",pod="api-1",pod_uid="u2"} 0.25
# TYPE lantern_pod_cpu_pressure_full_avg10 gauge
lantern_pod_cpu_pressure_full_avg10{namespace="app",pod="api-0",pod_uid="u1"} 4
# TYPE lantern_pod_cpu_throttled_usec_total counter
lantern_pod_cpu_throttled_usec_total{namespace="app",pod="api-0",pod_uid="u1"} 1000
lantern_pod_cpu_throttled_usec_total{namespace="app",pod="orphan",pod_uid="u9"} 5
# TYPE lantern_pod_cpu_nr_throttled_total counter
lantern_pod_cpu_nr_throttled_total{namespace="app",pod="api-0",pod_uid="u1"} 3
`

func agentServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestOnceFillsStoreThroughSignal(t *testing.T) {
	srv := agentServer(t, agentPage)
	now := time.Unix(1_700_000_000, 0)
	store := NewStore(30 * time.Second)
	store.now = func() time.Time { return now }
	p := &Poller{
		List:   func(context.Context) ([]Target, error) { return []Target{{Node: "n1", URL: srv.URL}}, nil },
		HTTP:   srv.Client(),
		Signal: signal.New(),
		Store:  store,
	}
	p.Once(context.Background())

	v, ok := store.Get("app", "api-0")
	if !ok || v.Pressure != 12.5 || !v.At.Equal(now) {
		t.Fatalf("api-0 = %+v %v, want 12.5 (stub passes raw PSI)", v, ok)
	}
	if _, ok := store.Get("app", "orphan"); ok {
		t.Fatal("a pod without the PSI gauge must not be stored")
	}

	now = now.Add(31 * time.Second)
	if _, ok := store.Get("app", "api-0"); ok {
		t.Fatal("stale value must not be served")
	}
}

func TestPodSamplesReadsAllFields(t *testing.T) {
	srv := agentServer(t, agentPage)
	got, err := scrapeAgent(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	want := signal.Sample{CPUSomeAvg10: 12.5, CPUFullAvg10: 4, CPUThrottledUsecTotal: 1000, CPUNrThrottledTotal: 3}
	if got["app/api-0"] != want {
		t.Fatalf("api-0 = %+v, want %+v", got["app/api-0"], want)
	}
	if len(got) != 2 {
		t.Fatalf("got %d pods, want 2", len(got))
	}
}

func TestDeadAgentIsSkipped(t *testing.T) {
	srv := agentServer(t, agentPage)
	store := NewStore(time.Minute)
	p := &Poller{
		List: func(context.Context) ([]Target, error) {
			return []Target{{Node: "dead", URL: "http://127.0.0.1:1/metrics"}, {Node: "n1", URL: srv.URL}}, nil
		},
		HTTP:   &http.Client{Timeout: time.Second},
		Signal: signal.New(),
		Store:  store,
	}
	p.Once(context.Background())
	if _, ok := store.Get("app", "api-1"); !ok {
		t.Fatal("live agent's pods must still be stored")
	}
}
