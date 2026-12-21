// Package signal turns raw per-pod PSI samples into the Pressure value the
// HPA scales on (pods/lantern_pressure).
//
// Grady's core: the bodies of Update and the Signal state are his. Agents
// write only the types, the wiring around them and tests. See DESIGN.md
// section 4.4 and PLAN.md M6.
package signal

import "time"

// Sample is one scrape of one pod from its node's Lantern agent
// (metric names in DESIGN.md section 6).
type Sample struct {
	At time.Time
	// CPUSomeAvg10 and CPUFullAvg10 are percent 0-100.
	CPUSomeAvg10 float64
	CPUFullAvg10 float64
	// Counters since the pod started; compare two samples for a rate.
	CPUThrottledUsecTotal float64
	CPUNrThrottledTotal   float64
}

// Signal keeps whatever per-pod state the scaling signal needs.
type Signal struct {
	// TODO(grady): per-pod window, baseline and throttle state.
}

// New returns an empty Signal.
func New() *Signal { return &Signal{} }

// Update feeds one sample for pod ("namespace/name") and returns the
// value to serve as lantern_pressure. Samples arrive in time order per pod.
// It is called from one goroutine only.
func (s *Signal) Update(pod string, in Sample) float64 {
	// TODO(grady): window, per-workload baseline and the self-throttling
	// rule (high PSI caused by the pod's own CPU limit must not scale out).
	// Until then the raw PSI value passes through unchanged.
	_ = pod
	return in.CPUSomeAvg10
}

// Forget drops state for a pod that is gone.
func (s *Signal) Forget(pod string) {
	// TODO(grady): drop per-pod state.
	_ = pod
}
