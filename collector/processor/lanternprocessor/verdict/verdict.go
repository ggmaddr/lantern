// Package verdict names the layer at fault for one slow span.
//
// Grady's core: the body of Decide is his. Agents write only the types,
// the wiring around it and tests. See DESIGN.md section 7.
package verdict

import (
	"time"

	"github.com/gradyta/lantern/collector/processor/lanternprocessor/evidence"
)

// Kind is the value of the lantern.verdict span attribute.
type Kind string

// The verdict values, as listed in DESIGN.md section 6.
const (
	InApp       Kind = "in_app"
	CPUSched    Kind = "cpu_sched"
	CPUThrottle Kind = "cpu_throttle"
	DNS         Kind = "dns"
	Conntrack   Kind = "conntrack"
	Network     Kind = "network"
	Downstream  Kind = "downstream"
	Unknown     Kind = "unknown"
)

// AllKinds lists every verdict value, in DESIGN.md order.
var AllKinds = []Kind{InApp, CPUSched, CPUThrottle, DNS, Conntrack, Network, Downstream, Unknown}

// Span is what the processor knows about one slow span.
type Span struct {
	Name   string
	Start  time.Time
	End    time.Time
	PodUID string
	Node   string
	// Peer is the remote address the span talked to, if the span says so.
	Peer string
	// Children are the span's direct children found in the same batch.
	Children []Child
}

// Child is one direct child span.
type Child struct {
	Name  string
	Start time.Time
	End   time.Time
}

// Duration is End minus Start.
func (s Span) Duration() time.Duration { return s.End.Sub(s.Start) }

// Verdict is the output for one span.
type Verdict struct {
	Kind Kind
	// Confidence is between 0 and 1.
	Confidence float64
	// RunnerUp is the second most likely kind, or "" if none.
	RunnerUp Kind
	// Drivers names the evidence fields that drove the verdict,
	// for example "cpu.runq_wait_us_total".
	Drivers []string
}

// Decide returns the verdict for span given the agent's evidence.
// The processor never calls it with nil evidence (that is Unknown).
func Decide(span Span, ev *evidence.Response) Verdict {
	// TODO(grady): the attribution rules (DESIGN.md section 7):
	//   - downstream first: a child covering most of the span;
	//   - then kernel evidence ranked by time explained;
	//   - in_app when nothing explains a meaningful share;
	//   - two close kinds: report both, lower the confidence.
	_ = span
	_ = ev
	return Verdict{Kind: Unknown}
}
