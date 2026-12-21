//go:build grady

// Failing tests for Grady's score (DESIGN.md section 4.4). They fail
// against the TODO(grady) stub on purpose. Run with: make go-test-grady
// The PSI values are fixtures, not measurements.
package pressurescore

import (
	"testing"
	"time"
)

func TestCalmNodeBeatsPressuredNode(t *testing.T) {
	calm := Input{Node: "calm", PSIKnown: true, CPUSomeAvg10: 1, PSIAge: time.Second, PodIsLatencyCritical: true}
	hot := Input{Node: "hot", PSIKnown: true, CPUSomeAvg10: 60, PSIAge: time.Second, PodIsLatencyCritical: true}
	if Score(calm) <= Score(hot) {
		t.Errorf("calm %d should beat hot %d", Score(calm), Score(hot))
	}
}

func TestLatencyCriticalNeighboursLowerTheScore(t *testing.T) {
	alone := Input{PSIKnown: true, CPUSomeAvg10: 10, PodIsLatencyCritical: true}
	crowded := alone
	crowded.LatencyCriticalPods = 5
	if Score(alone) <= Score(crowded) {
		t.Errorf("alone %d should beat crowded %d", Score(alone), Score(crowded))
	}
}

func TestMissingPSIIsNotBetterThanCalm(t *testing.T) {
	calm := Input{PSIKnown: true, CPUSomeAvg10: 1, PSIAge: time.Second}
	missing := Input{}
	if Score(missing) > Score(calm) {
		t.Errorf("missing PSI %d should not beat a calm node %d", Score(missing), Score(calm))
	}
}
