package pressurescore

import "testing"

func TestScoreInRange(t *testing.T) {
	for _, in := range []Input{{}, {PSIKnown: true, CPUSomeAvg10: 100, LatencyCriticalPods: 10, PodIsLatencyCritical: true}} {
		if s := Score(in); s < 0 || s > MaxScore {
			t.Errorf("Score(%+v) = %d, outside [0, %d]", in, s, MaxScore)
		}
	}
}
