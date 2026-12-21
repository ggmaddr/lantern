package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	corelisters "k8s.io/client-go/listers/core/v1"
	"k8s.io/client-go/tools/cache"
	cmprovider "sigs.k8s.io/custom-metrics-apiserver/pkg/provider"

	"github.com/gradyta/lantern/adapter/pkg/scrape"
	"github.com/gradyta/lantern/adapter/pkg/signal"
)

var info = cmprovider.CustomMetricInfo{GroupResource: podsGR, Namespaced: true, Metric: MetricName}

// setup serves api-0 and db-0 from a fake agent; api-1 has no value.
func setup(t *testing.T) *Provider {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("lantern_pod_cpu_pressure_some_avg10{namespace=\"app\",pod=\"api-0\"} 7.5\n" +
			"lantern_pod_cpu_pressure_some_avg10{namespace=\"app\",pod=\"db-0\"} 1\n"))
	}))
	t.Cleanup(srv.Close)
	idx := cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{})
	for _, p := range []*v1.Pod{
		{ObjectMeta: metav1.ObjectMeta{Namespace: "app", Name: "api-0", Labels: map[string]string{"app": "api"}}},
		{ObjectMeta: metav1.ObjectMeta{Namespace: "app", Name: "api-1", Labels: map[string]string{"app": "api"}}},
		{ObjectMeta: metav1.ObjectMeta{Namespace: "app", Name: "db-0", Labels: map[string]string{"app": "db"}}},
	} {
		if err := idx.Add(p); err != nil {
			t.Fatal(err)
		}
	}
	store := scrape.NewStore(time.Hour)
	poller := &scrape.Poller{
		List:   func(context.Context) ([]scrape.Target, error) { return []scrape.Target{{URL: srv.URL}}, nil },
		HTTP:   srv.Client(),
		Signal: signal.New(),
		Store:  store,
	}
	poller.Once(context.Background())
	return New(store, corelisters.NewPodLister(idx))
}

func TestListAllMetrics(t *testing.T) {
	got := setup(t).ListAllMetrics()
	if len(got) != 1 || got[0] != info {
		t.Fatalf("got %+v", got)
	}
}

func TestGetMetricByName(t *testing.T) {
	p := setup(t)
	bad := info
	bad.Metric = "cpu"
	if _, err := p.GetMetricByName(context.Background(), types.NamespacedName{Namespace: "app", Name: "api-0"}, bad, labels.Everything()); err == nil {
		t.Fatal("want not-found for another metric")
	}
	if _, err := p.GetMetricByName(context.Background(), types.NamespacedName{Namespace: "app", Name: "api-1"}, info, labels.Everything()); err == nil {
		t.Fatal("want not-found for a pod with no value")
	}
	mv, err := p.GetMetricByName(context.Background(), types.NamespacedName{Namespace: "app", Name: "api-0"}, info, labels.Everything())
	if err != nil || mv.Value.MilliValue() != 7500 {
		t.Fatalf("api-0 = %+v, %v; want 7500m", mv, err)
	}
}

func TestMetricValueIsMilli(t *testing.T) {
	mv := metricValue(types.NamespacedName{Namespace: "app", Name: "api-0"}, scrape.Value{Pressure: 12.345, At: time.Unix(5, 0)})
	if mv.Value.MilliValue() != 12345 || mv.DescribedObject.Kind != "Pod" || mv.Metric.Name != MetricName {
		t.Fatalf("got %+v", mv)
	}
}

func TestGetMetricBySelectorSkipsPodsWithoutValues(t *testing.T) {
	p := setup(t)
	sel := labels.SelectorFromSet(labels.Set{"app": "api"})
	list, err := p.GetMetricBySelector(context.Background(), "app", sel, info, labels.Everything())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].DescribedObject.Name != "api-0" {
		t.Fatalf("want only api-0 (api-1 has no value, db-0 not selected), got %+v", list.Items)
	}
}
