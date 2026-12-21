// Package pressurescore scores a node for a pod from CPU pressure.
//
// Grady's core: the body of Score is his. Agents write only the types,
// the wiring around it and tests. See DESIGN.md section 4.4.
package pressurescore

import "time"

// MaxScore is the scheduler framework's MaxNodeScore (checked by a test).
const MaxScore int64 = 100

// Neutral is the placeholder score the stub returns for every node.
const Neutral = MaxScore / 2

// Input is what the plugin knows about one candidate node.
type Input struct {
	Node string
	// CPUSomeAvg10 is the node's CPU PSI "some" avg10, percent 0-100,
	// from the node's Lantern agent. Valid only when PSIKnown.
	CPUSomeAvg10 float64
	PSIKnown     bool
	// PSIAge is how old the PSI sample is.
	PSIAge time.Duration
	// LatencyCriticalPods counts pods on the node with the
	// latency-critical label (not counting the pod being scheduled).
	LatencyCriticalPods int
	// PodIsLatencyCritical is true when the pod being scheduled has the label.
	PodIsLatencyCritical bool
}

// Score returns a score in [0, MaxScore]; higher means a better node.
func Score(in Input) int64 {
	// TODO(grady): score from node CPU PSI and the latency-critical pods
	// already there (DESIGN.md section 4.4). Decide what stale or
	// missing PSI means.
	_ = in
	return Neutral
}
