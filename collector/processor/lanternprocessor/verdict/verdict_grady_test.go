//go:build grady

// Failing tests for Grady's verdict rules (DESIGN.md section 7).
// They fail against the TODO(grady) stub on purpose. Run them with:
//
//	make go-test-grady
//
// The evidence values are made-up fixtures chosen so one layer clearly
// dominates; they are not measurements.
package verdict

import (
	"testing"
	"time"

	"github.com/gradyta/lantern/collector/processor/lanternprocessor/evidence"
)

var base = time.Unix(1_700_000_000, 0)

// span returns a 1 s span with the given children.
func span(children ...Child) Span {
	return Span{Name: "GET /api", Start: base, End: base.Add(time.Second), PodUID: "pod-1", Node: "n1", Children: children}
}

func allCovered() *evidence.Response {
	return &evidence.Response{
		Coverage:  []string{evidence.KindTCP, evidence.KindDNS, evidence.KindConntrack, evidence.KindCPU, evidence.KindPSI},
		TCP:       &evidence.TCP{},
		Conntrack: &evidence.Conntrack{},
		CPU:       &evidence.CPU{},
		PSI:       &evidence.PSI{},
	}
}

func TestDecide(t *testing.T) {
	cases := []struct {
		name string
		span Span
		ev   func() *evidence.Response
		want Kind
	}{
		{
			name: "child span covers most of the duration",
			span: span(Child{Name: "store", Start: base.Add(20 * time.Millisecond), End: base.Add(970 * time.Millisecond)}),
			ev:   allCovered,
			want: Downstream,
		},
		{
			name: "run-queue wait explains most of the span",
			span: span(),
			ev: func() *evidence.Response {
				e := allCovered()
				e.CPU.RunqWaitUsTotal = 800_000
				e.PSI.CPUSomeAvg10 = 60
				return e
			},
			want: CPUSched,
		},
		{
			name: "CFS throttling explains most of the span",
			span: span(),
			ev: func() *evidence.Response {
				e := allCovered()
				e.CPU.ThrottledUs = 700_000
				e.CPU.NrThrottled = 7
				return e
			},
			want: CPUThrottle,
		},
		{
			name: "slow DNS answer",
			span: span(),
			ev: func() *evidence.Response {
				e := allCovered()
				e.DNS = []evidence.DNSAnswer{{QnameHash: "ab", LatencyUs: 900_000}}
				return e
			},
			want: DNS,
		},
		{
			name: "retransmit timeouts",
			span: span(),
			ev: func() *evidence.Response {
				e := allCovered()
				e.TCP.Retransmits, e.TCP.RTOEvents = 4, 3
				return e
			},
			want: Network,
		},
		{
			name: "conntrack insert failures",
			span: span(),
			ev: func() *evidence.Response {
				e := allCovered()
				e.Conntrack.Drops, e.Conntrack.InsertFailed = 5, 5
				e.TCP.SYNRetries = 2
				return e
			},
			want: Conntrack,
		},
		{
			name: "no kernel evidence explains the time",
			span: span(),
			ev:   allCovered,
			want: InApp,
		},
		{
			name: "no probe was live, so no layer can be blamed",
			span: span(),
			ev:   func() *evidence.Response { return &evidence.Response{} },
			want: Unknown,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Decide(tc.span, tc.ev())
			if got.Kind != tc.want {
				t.Errorf("Decide() = %q, want %q", got.Kind, tc.want)
			}
			if got.Confidence < 0 || got.Confidence > 1 {
				t.Errorf("confidence %v outside [0, 1]", got.Confidence)
			}
		})
	}
}

// Two kinds that explain similar time: report a runner-up and lower confidence.
func TestDecideCloseCallHasRunnerUp(t *testing.T) {
	clearCall := allCovered()
	clearCall.CPU.RunqWaitUsTotal = 800_000
	closeCall := allCovered()
	closeCall.CPU.RunqWaitUsTotal = 400_000
	closeCall.DNS = []evidence.DNSAnswer{{QnameHash: "ab", LatencyUs: 400_000}}

	a := Decide(span(), clearCall)
	b := Decide(span(), closeCall)
	if b.RunnerUp == "" {
		t.Errorf("close call has no runner-up: %+v", b)
	}
	if b.Confidence >= a.Confidence {
		t.Errorf("close call confidence %v should be below clear call %v", b.Confidence, a.Confidence)
	}
	if len(a.Drivers) == 0 {
		t.Errorf("verdict names no drivers: %+v", a)
	}
}
