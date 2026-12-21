package lanternprocessor

import (
	"go.opentelemetry.io/collector/pdata/ptrace"

	"github.com/gradyta/lantern/collector/processor/lanternprocessor/agentclient"
	"github.com/gradyta/lantern/collector/processor/lanternprocessor/evidence"
	"github.com/gradyta/lantern/collector/processor/lanternprocessor/verdict"
)

// Span attribute names. They must match DESIGN.md section 6;
// attributes_test.go checks that.
const (
	AttrVerdict      = "lantern.verdict"
	AttrConfidence   = "lantern.confidence"
	AttrRunnerUp     = "lantern.runner_up"
	AttrDrivers      = "lantern.drivers"
	AttrAgentQueryMs = "lantern.agent_query_ms"
	AttrAgentOutcome = "lantern.agent_outcome"
	// AttrEvidencePrefix + "<kind>.<field>", e.g. lantern.evidence.tcp.retransmits.
	AttrEvidencePrefix = "lantern.evidence."
	AttrCoverage       = "lantern.evidence.coverage"
	AttrLossy          = "lantern.evidence.lossy"

	// Span event names, one event per evidence list item.
	EventDNS     = "lantern.evidence.dns"
	EventTCPPeer = "lantern.evidence.tcp.peer"
)

func writeAttributes(s ptrace.Span, v verdict.Verdict, ev *evidence.Response, queryMs float64, outcome agentclient.Outcome, events bool) {
	a := s.Attributes()
	a.PutStr(AttrVerdict, string(v.Kind))
	a.PutDouble(AttrConfidence, v.Confidence)
	if v.RunnerUp != "" {
		a.PutStr(AttrRunnerUp, string(v.RunnerUp))
	}
	if len(v.Drivers) > 0 {
		sl := a.PutEmptySlice(AttrDrivers)
		for _, d := range v.Drivers {
			sl.AppendEmpty().SetStr(d)
		}
	}
	if outcome != "" {
		a.PutStr(AttrAgentOutcome, string(outcome))
	}
	if outcome != "" && outcome != agentclient.OutcomeNoEndpoint {
		a.PutDouble(AttrAgentQueryMs, queryMs)
	}
	if ev == nil {
		return
	}

	cov := a.PutEmptySlice(AttrCoverage)
	for _, c := range ev.Coverage {
		cov.AppendEmpty().SetStr(c)
	}
	a.PutBool(AttrLossy, ev.Lossy)

	put := func(kind, field string, n uint64) { a.PutInt(AttrEvidencePrefix+kind+"."+field, int64(n)) }
	putF := func(kind, field string, f float64) { a.PutDouble(AttrEvidencePrefix+kind+"."+field, f) }

	if t := ev.TCP; t != nil {
		put(evidence.KindTCP, "retransmits", t.Retransmits)
		put(evidence.KindTCP, "rto_events", t.RTOEvents)
		put(evidence.KindTCP, "syn_retries", t.SYNRetries)
		put(evidence.KindTCP, "srtt_us_max", t.SRTTUsMax)
		if events {
			for _, peer := range t.Peers {
				e := s.Events().AppendEmpty()
				e.SetName(EventTCPPeer)
				e.SetTimestamp(s.StartTimestamp())
				ea := e.Attributes()
				ea.PutStr("peer", peer.Peer)
				ea.PutInt("retransmits", int64(peer.Retransmits))
				ea.PutInt("rto_events", int64(peer.RTOEvents))
				ea.PutInt("syn_retries", int64(peer.SYNRetries))
				ea.PutInt("srtt_us_max", int64(peer.SRTTUsMax))
			}
		}
	}
	if len(ev.DNS) > 0 {
		var maxUs uint64
		for _, d := range ev.DNS {
			maxUs = max(maxUs, d.LatencyUs)
		}
		put(evidence.KindDNS, "answers", uint64(len(ev.DNS)))
		put(evidence.KindDNS, "latency_us_max", maxUs)
		if events {
			for _, d := range ev.DNS {
				e := s.Events().AppendEmpty()
				e.SetName(EventDNS)
				e.SetTimestamp(s.StartTimestamp())
				ea := e.Attributes()
				ea.PutStr("qname_hash", d.QnameHash)
				ea.PutInt("latency_us", int64(d.LatencyUs))
				ea.PutInt("rcode", int64(d.Rcode))
			}
		}
	}
	if c := ev.Conntrack; c != nil {
		put(evidence.KindConntrack, "drops", c.Drops)
		put(evidence.KindConntrack, "insert_failed", c.InsertFailed)
	}
	if c := ev.CPU; c != nil {
		put(evidence.KindCPU, "runq_wait_us_total", c.RunqWaitUsTotal)
		put(evidence.KindCPU, "runq_wait_us_p99", c.RunqWaitUsP99)
		put(evidence.KindCPU, "throttled_us", c.ThrottledUs)
		put(evidence.KindCPU, "nr_throttled", c.NrThrottled)
	}
	if ps := ev.PSI; ps != nil {
		putF(evidence.KindPSI, "cpu_some_avg10", ps.CPUSomeAvg10)
		putF(evidence.KindPSI, "cpu_full_avg10", ps.CPUFullAvg10)
		putF(evidence.KindPSI, "memory_some_avg10", ps.MemorySomeAvg10)
		putF(evidence.KindPSI, "io_some_avg10", ps.IOSomeAvg10)
	}
}
