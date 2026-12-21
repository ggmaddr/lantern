// Package evidence holds the agent's evidence query response, exactly as
// DESIGN.md section 6 defines it. Change DESIGN.md first, then this file.
package evidence

// Response is the body of GET /evidence?pod_uid=&peer=&from=&to= on a node
// agent. One object per evidence kind; a nil kind means the agent sent none.
type Response struct {
	PodUID        string `json:"pod_uid"`
	Node          string `json:"node"`
	WindowStartNs int64  `json:"window_start_ns"`
	WindowEndNs   int64  `json:"window_end_ns"`

	TCP       *TCP        `json:"tcp,omitempty"`
	DNS       []DNSAnswer `json:"dns,omitempty"`
	Conntrack *Conntrack  `json:"conntrack,omitempty"`
	CPU       *CPU        `json:"cpu,omitempty"`
	PSI       *PSI        `json:"psi,omitempty"`

	// Coverage lists the probes that were live in the window, so "no
	// evidence" and "probe down" differ. Values are Kind* constants.
	Coverage []string `json:"coverage"`
	// Lossy is true when the ring buffer dropped events in the window.
	Lossy bool `json:"lossy"`
}

// Evidence kinds, as used in Coverage and in span attribute names.
const (
	KindTCP       = "tcp"
	KindDNS       = "dns"
	KindConntrack = "conntrack"
	KindCPU       = "cpu"
	KindPSI       = "psi"
)

// TCP is per-pod TCP evidence in the window, with a per-peer breakdown.
type TCP struct {
	Retransmits uint64    `json:"retransmits"`
	RTOEvents   uint64    `json:"rto_events"`
	SYNRetries  uint64    `json:"syn_retries"`
	SRTTUsMax   uint64    `json:"srtt_us_max"`
	Peers       []TCPPeer `json:"peers,omitempty"`
}

// TCPPeer is the same counters for one remote address ("ip:port").
type TCPPeer struct {
	Peer        string `json:"peer"`
	Retransmits uint64 `json:"retransmits"`
	RTOEvents   uint64 `json:"rto_events"`
	SYNRetries  uint64 `json:"syn_retries"`
	SRTTUsMax   uint64 `json:"srtt_us_max"`
}

// DNSAnswer is one DNS answer seen in the window.
type DNSAnswer struct {
	// QnameHash is a hex string so it survives JSON number precision.
	QnameHash string `json:"qname_hash"`
	LatencyUs uint64 `json:"latency_us"`
	Rcode     int    `json:"rcode"`
}

// Conntrack is conntrack trouble seen in the pod's network namespace.
type Conntrack struct {
	Drops        uint64 `json:"drops"`
	InsertFailed uint64 `json:"insert_failed"`
}

// CPU is scheduler evidence for the pod's threads and cgroup.
type CPU struct {
	RunqWaitUsTotal uint64 `json:"runq_wait_us_total"`
	RunqWaitUsP99   uint64 `json:"runq_wait_us_p99"`
	ThrottledUs     uint64 `json:"throttled_us"`
	NrThrottled     uint64 `json:"nr_throttled"`
}

// PSI is the pod cgroup's pressure (avg10 values, percent 0-100).
type PSI struct {
	CPUSomeAvg10    float64 `json:"cpu_some_avg10"`
	CPUFullAvg10    float64 `json:"cpu_full_avg10"`
	MemorySomeAvg10 float64 `json:"memory_some_avg10"`
	IOSomeAvg10     float64 `json:"io_some_avg10"`
}

// Covered reports whether the agent says the probe for kind was live.
func (r *Response) Covered(kind string) bool {
	if r == nil {
		return false
	}
	for _, c := range r.Coverage {
		if c == kind {
			return true
		}
	}
	return false
}
