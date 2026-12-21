// Package provider serves pods/lantern_pressure through the custom metrics
// API (sigs.k8s.io/custom-metrics-apiserver).
package provider

import (
	"context"
	"math"

	apierr "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	corelisters "k8s.io/client-go/listers/core/v1"
	"k8s.io/metrics/pkg/apis/custom_metrics"
	cmprovider "sigs.k8s.io/custom-metrics-apiserver/pkg/provider"

	"github.com/gradyta/lantern/adapter/pkg/scrape"
)

// MetricName is the custom pod metric the HPA reads (DESIGN.md section 4.4).
const MetricName = "lantern_pressure"

var podsGR = schema.GroupResource{Resource: "pods"}

// Provider implements cmprovider.CustomMetricsProvider.
type Provider struct {
	store *scrape.Store
	pods  corelisters.PodLister
}

var _ cmprovider.CustomMetricsProvider = (*Provider)(nil)

// New returns a Provider reading values from store and pod labels from pods.
func New(store *scrape.Store, pods corelisters.PodLister) *Provider {
	return &Provider{store: store, pods: pods}
}

// ListAllMetrics implements cmprovider.CustomMetricsProvider.
func (p *Provider) ListAllMetrics() []cmprovider.CustomMetricInfo {
	return []cmprovider.CustomMetricInfo{{GroupResource: podsGR, Namespaced: true, Metric: MetricName}}
}

func supported(info cmprovider.CustomMetricInfo) bool {
	return info.Metric == MetricName && info.Namespaced &&
		(info.GroupResource == podsGR || info.GroupResource == schema.GroupResource{Group: "", Resource: "pod"})
}

// GetMetricByName implements cmprovider.CustomMetricsProvider.
func (p *Provider) GetMetricByName(_ context.Context, name types.NamespacedName, info cmprovider.CustomMetricInfo, _ labels.Selector) (*custom_metrics.MetricValue, error) {
	if !supported(info) {
		return nil, cmprovider.NewMetricNotFoundError(info.GroupResource, info.Metric)
	}
	v, ok := p.store.Get(name.Namespace, name.Name)
	if !ok {
		return nil, cmprovider.NewMetricNotFoundForError(info.GroupResource, info.Metric, name.Name)
	}
	mv := metricValue(name, v)
	return &mv, nil
}

// GetMetricBySelector implements cmprovider.CustomMetricsProvider. Pods
// without a fresh value are left out, as the HPA expects.
func (p *Provider) GetMetricBySelector(_ context.Context, namespace string, selector labels.Selector, info cmprovider.CustomMetricInfo, _ labels.Selector) (*custom_metrics.MetricValueList, error) {
	if !supported(info) {
		return nil, cmprovider.NewMetricNotFoundError(info.GroupResource, info.Metric)
	}
	pods, err := p.pods.Pods(namespace).List(selector)
	if err != nil {
		return nil, apierr.NewInternalError(err)
	}
	out := &custom_metrics.MetricValueList{Items: []custom_metrics.MetricValue{}}
	for _, pod := range pods {
		name := types.NamespacedName{Namespace: pod.Namespace, Name: pod.Name}
		if v, ok := p.store.Get(name.Namespace, name.Name); ok {
			out.Items = append(out.Items, metricValue(name, v))
		}
	}
	return out, nil
}

// metricValue serves the value as a milli-quantity, so 12.345 becomes "12345m".
func metricValue(name types.NamespacedName, v scrape.Value) custom_metrics.MetricValue {
	return custom_metrics.MetricValue{
		DescribedObject: custom_metrics.ObjectReference{
			Kind:       "Pod",
			APIVersion: "/v1",
			Namespace:  name.Namespace,
			Name:       name.Name,
		},
		Metric:    custom_metrics.MetricIdentifier{Name: MetricName},
		Timestamp: metav1.NewTime(v.At),
		Value:     *resource.NewMilliQuantity(int64(math.Round(v.Pressure*1000)), resource.DecimalSI),
	}
}
