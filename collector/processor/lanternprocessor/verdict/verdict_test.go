package verdict

import "testing"

func TestAllKindsUnique(t *testing.T) {
	seen := map[Kind]bool{}
	for _, k := range AllKinds {
		if seen[k] {
			t.Errorf("duplicate kind %q", k)
		}
		seen[k] = true
	}
	if len(AllKinds) != 8 {
		t.Errorf("DESIGN.md section 6 lists 8 verdicts, AllKinds has %d", len(AllKinds))
	}
}
