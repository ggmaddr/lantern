//go:build grady

// Failing tests for Grady's Pressure signal (PLAN.md M6). They fail
// against the TODO(grady) stub on purpose. Run with: make go-test-grady
// The values are fixtures, not measurements.
package signal

import (
	"testing"
	"time"
)

var t0 = time.Unix(1_700_000_000, 0)

// feed sends n samples 5 s apart and returns the last value.
func feed(s *Signal, pod string, n int, mk func(i int) Sample) float64 {
	var v float64
	for i := 0; i < n; i++ {
		in := mk(i)
		in.At = t0.Add(time.Duration(i) * 5 * time.Second)
		v = s.Update(pod, in)
	}
	return v
}

// Same PSI, but one pod is throttled by its own CPU limit: that pod must
// get a lower signal, because adding replicas does not fix a tight limit.
func TestSelfThrottlingDoesNotLookLikeContention(t *testing.T) {
	s := New()
	neighbour := feed(s, "app/victim", 12, func(int) Sample {
		return Sample{CPUSomeAvg10: 40}
	})
	throttled := feed(s, "app/limited", 12, func(i int) Sample {
		return Sample{CPUSomeAvg10: 40, CPUThrottledUsecTotal: float64(i) * 2_000_000, CPUNrThrottledTotal: float64(i) * 50}
	})
	if throttled >= neighbour {
		t.Errorf("self-throttled %v should be below contended %v", throttled, neighbour)
	}
}

// One short spike should not move the signal as much as sustained pressure.
func TestShortSpikeIsDamped(t *testing.T) {
	s := New()
	spike := feed(s, "app/spike", 12, func(i int) Sample {
		if i == 11 {
			return Sample{CPUSomeAvg10: 80}
		}
		return Sample{CPUSomeAvg10: 2}
	})
	sustained := feed(s, "app/steady", 12, func(int) Sample { return Sample{CPUSomeAvg10: 80} })
	if spike >= sustained {
		t.Errorf("spike %v should be below sustained %v", spike, sustained)
	}
}
