package signal

import (
	"testing"
	"time"
)

func TestStubPassesRawPSIThrough(t *testing.T) {
	s := New()
	if got := s.Update("app/api-0", Sample{At: time.Unix(0, 0), CPUSomeAvg10: 12.5}); got != 12.5 {
		t.Fatalf("Update = %v, want the raw 12.5 from the stub", got)
	}
	s.Forget("app/api-0")
}
