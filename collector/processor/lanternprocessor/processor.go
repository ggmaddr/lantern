package lanternprocessor

import (
	"context"
	"net"
	"strconv"
	"sync"
	"time"

	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/processor"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"

	"github.com/gradyta/lantern/collector/processor/lanternprocessor/agentclient"
	"github.com/gradyta/lantern/collector/processor/lanternprocessor/evidence"
	"github.com/gradyta/lantern/collector/processor/lanternprocessor/verdict"
)

// Resource attributes set by the k8sattributes processor.
const (
	resNodeName = "k8s.node.name"
	resPodUID   = "k8s.pod.uid"
)

// Span attributes that name the remote peer, most specific first.
var peerAttrs = [][2]string{
	{"network.peer.address", "network.peer.port"},
	{"server.address", "server.port"},
	{"net.peer.name", "net.peer.port"},
}

const scopeName = "github.com/gradyta/lantern/collector/processor/lanternprocessor"

type lanternProcessor struct {
	cfg     *Config
	logger  *zap.Logger
	client  *agentclient.Client
	queryMs metric.Float64Histogram
	decide  func(verdict.Span, *evidence.Response) verdict.Verdict
}

func newLanternProcessor(set processor.Settings, cfg *Config) (*lanternProcessor, error) {
	meter := set.MeterProvider.Meter(scopeName)
	hist, err := meter.Float64Histogram(
		AttrAgentQueryMs,
		metric.WithDescription("Time to query a node agent for evidence, per slow span."),
		metric.WithUnit("ms"),
	)
	if err != nil {
		return nil, err
	}
	resolver := agentclient.TemplateResolver{Template: cfg.AgentEndpoint, Static: cfg.AgentEndpoints}
	return &lanternProcessor{
		cfg:     cfg,
		logger:  set.Logger,
		client:  agentclient.New(resolver, cfg.Timeout),
		queryMs: hist,
		decide:  verdict.Decide,
	}, nil
}

func (p *lanternProcessor) shutdown(context.Context) error {
	if t, ok := p.client.HTTP.Transport.(interface{ CloseIdleConnections() }); ok {
		t.CloseIdleConnections()
	}
	return nil
}

// job is one slow span waiting for its verdict.
type job struct {
	span    ptrace.Span
	in      verdict.Span
	ev      *evidence.Response
	outcome agentclient.Outcome
	queryMs float64
}

type childKey struct {
	trace  pcommon.TraceID
	parent pcommon.SpanID
}

func (p *lanternProcessor) processTraces(ctx context.Context, td ptrace.Traces) (ptrace.Traces, error) {
	children := indexChildren(td)

	var jobs []*job
	rss := td.ResourceSpans()
	for i := 0; i < rss.Len(); i++ {
		rs := rss.At(i)
		node := stringAttr(rs.Resource().Attributes(), resNodeName)
		pod := stringAttr(rs.Resource().Attributes(), resPodUID)
		sss := rs.ScopeSpans()
		for j := 0; j < sss.Len(); j++ {
			spans := sss.At(j).Spans()
			for k := 0; k < spans.Len(); k++ {
				s := spans.At(k)
				start, end := s.StartTimestamp().AsTime(), s.EndTimestamp().AsTime()
				if end.Sub(start) < p.cfg.SlowThreshold {
					continue
				}
				jobs = append(jobs, &job{
					span: s,
					in: verdict.Span{
						Name:     s.Name(),
						Start:    start,
						End:      end,
						PodUID:   pod,
						Node:     node,
						Peer:     peerOf(s.Attributes()),
						Children: children[childKey{s.TraceID(), s.SpanID()}],
					},
				})
			}
		}
	}

	p.queryAll(ctx, jobs)

	for _, j := range jobs {
		v := verdict.Verdict{Kind: verdict.Unknown}
		if j.ev != nil {
			v = p.decide(j.in, j.ev)
		}
		writeAttributes(j.span, v, j.ev, j.queryMs, j.outcome, p.cfg.SpanEvents)
	}
	return td, nil
}

// queryAll runs the agent queries with at most MaxConcurrency in flight.
func (p *lanternProcessor) queryAll(ctx context.Context, jobs []*job) {
	sem := make(chan struct{}, p.cfg.MaxConcurrency)
	var wg sync.WaitGroup
	for _, j := range jobs {
		if j.in.Node == "" || j.in.PodUID == "" {
			j.outcome = agentclient.OutcomeNoEndpoint
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(j *job) {
			defer wg.Done()
			defer func() { <-sem }()
			p.query(ctx, j)
		}(j)
	}
	wg.Wait()
}

func (p *lanternProcessor) query(ctx context.Context, j *job) {
	t0 := time.Now()
	ev, outcome, err := p.client.Evidence(ctx, agentclient.Query{
		Node:   j.in.Node,
		PodUID: j.in.PodUID,
		Peer:   j.in.Peer,
		From:   j.in.Start.Add(-p.cfg.WindowPadding),
		To:     j.in.End.Add(p.cfg.WindowPadding),
	})
	j.queryMs = float64(time.Since(t0).Microseconds()) / 1000
	j.ev, j.outcome = ev, outcome
	p.queryMs.Record(ctx, j.queryMs, metric.WithAttributes(attribute.String("outcome", string(outcome))))
	if err != nil {
		p.logger.Debug("agent query failed", zap.String("node", j.in.Node), zap.String("outcome", string(outcome)), zap.Error(err))
	}
}

func indexChildren(td ptrace.Traces) map[childKey][]verdict.Child {
	out := map[childKey][]verdict.Child{}
	rss := td.ResourceSpans()
	for i := 0; i < rss.Len(); i++ {
		sss := rss.At(i).ScopeSpans()
		for j := 0; j < sss.Len(); j++ {
			spans := sss.At(j).Spans()
			for k := 0; k < spans.Len(); k++ {
				s := spans.At(k)
				if s.ParentSpanID().IsEmpty() {
					continue
				}
				key := childKey{s.TraceID(), s.ParentSpanID()}
				out[key] = append(out[key], verdict.Child{
					Name:  s.Name(),
					Start: s.StartTimestamp().AsTime(),
					End:   s.EndTimestamp().AsTime(),
				})
			}
		}
	}
	return out
}

func stringAttr(m pcommon.Map, key string) string {
	if v, ok := m.Get(key); ok {
		return v.AsString()
	}
	return ""
}

func peerOf(m pcommon.Map) string {
	for _, pa := range peerAttrs {
		host := stringAttr(m, pa[0])
		if host == "" {
			continue
		}
		if port := stringAttr(m, pa[1]); port != "" {
			if _, err := strconv.Atoi(port); err == nil {
				return net.JoinHostPort(host, port)
			}
		}
		return host
	}
	return ""
}
