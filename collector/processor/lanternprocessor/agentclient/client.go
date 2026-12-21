// Package agentclient queries a node agent's evidence API over HTTP.
// Every call is bounded by a timeout; a slow or dead agent never blocks
// the collector pipeline.
package agentclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gradyta/lantern/collector/processor/lanternprocessor/evidence"
)

// maxBody caps how much of an agent response is read.
const maxBody = 1 << 20

// Outcome says how a query ended. It is the "outcome" attribute on the
// lantern.agent_query_ms histogram.
type Outcome string

// Query outcomes.
const (
	OutcomeOK         Outcome = "ok"
	OutcomeTimeout    Outcome = "timeout"
	OutcomeError      Outcome = "error"
	OutcomeBadStatus  Outcome = "bad_status"
	OutcomeBadBody    Outcome = "bad_body"
	OutcomeNoEndpoint Outcome = "no_endpoint"
)

// Query is one evidence request.
type Query struct {
	Node   string
	PodUID string
	Peer   string
	From   time.Time
	To     time.Time
}

// Resolver maps a node name to the base URL of that node's agent.
type Resolver interface {
	Resolve(node string) (string, bool)
}

// TemplateResolver replaces "{node}" in Template with the node name.
// Static entries win over the template.
type TemplateResolver struct {
	Template string
	Static   map[string]string
}

// Resolve implements Resolver.
func (r TemplateResolver) Resolve(node string) (string, bool) {
	if u, ok := r.Static[node]; ok {
		return u, true
	}
	if r.Template == "" || node == "" {
		return "", false
	}
	return strings.ReplaceAll(r.Template, "{node}", node), true
}

// Client queries agents.
type Client struct {
	HTTP     *http.Client
	Resolver Resolver
	Timeout  time.Duration
}

// New returns a Client with its own http.Client.
func New(resolver Resolver, timeout time.Duration) *Client {
	return &Client{
		HTTP:     &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()},
		Resolver: resolver,
		Timeout:  timeout,
	}
}

// Evidence asks the agent on q.Node for evidence. On any failure it
// returns a nil response, the outcome and the error.
func (c *Client) Evidence(ctx context.Context, q Query) (*evidence.Response, Outcome, error) {
	base, ok := c.Resolver.Resolve(q.Node)
	if !ok {
		return nil, OutcomeNoEndpoint, fmt.Errorf("no agent endpoint for node %q", q.Node)
	}
	u, err := url.Parse(strings.TrimRight(base, "/") + "/evidence")
	if err != nil {
		return nil, OutcomeError, err
	}
	v := url.Values{}
	v.Set("pod_uid", q.PodUID)
	if q.Peer != "" {
		v.Set("peer", q.Peer)
	}
	v.Set("from", strconv.FormatInt(q.From.UnixNano(), 10))
	v.Set("to", strconv.FormatInt(q.To.UnixNano(), 10))
	u.RawQuery = v.Encode()

	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, OutcomeError, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, OutcomeTimeout, err
		}
		return nil, OutcomeError, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return nil, OutcomeBadStatus, fmt.Errorf("agent %s: status %d", q.Node, resp.StatusCode)
	}
	var out evidence.Response
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&out); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, OutcomeTimeout, err
		}
		return nil, OutcomeBadBody, err
	}
	return &out, OutcomeOK, nil
}
