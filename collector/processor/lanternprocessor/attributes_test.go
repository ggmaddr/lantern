package lanternprocessor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"go.opentelemetry.io/collector/pdata/ptrace"

	"github.com/gradyta/lantern/collector/processor/lanternprocessor/agentclient"
	"github.com/gradyta/lantern/collector/processor/lanternprocessor/evidence"
	"github.com/gradyta/lantern/collector/processor/lanternprocessor/verdict"
)

// designSection6 returns the backticked names in DESIGN.md section 6.
func designSection6(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "DESIGN.md"))
	if err != nil {
		t.Fatalf("read DESIGN.md: %v", err)
	}
	doc := string(b)
	start := strings.Index(doc, "## 6. Interfaces")
	end := strings.Index(doc, "## 7.")
	if start < 0 || end < start {
		t.Fatal("DESIGN.md section 6 not found")
	}
	names := map[string]bool{}
	for _, m := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(doc[start:end], -1) {
		names[m[1]] = true
		// Split lists such as `{peer, retransmits, ...}` into single names.
		for _, f := range regexp.MustCompile(`[a-z0-9_.]+`).FindAllString(m[1], -1) {
			names[f] = true
		}
	}
	return names
}

func TestAttributeNamesMatchDesign(t *testing.T) {
	names := designSection6(t)
	for _, a := range []string{
		AttrVerdict, AttrConfidence, AttrRunnerUp, AttrDrivers, AttrAgentQueryMs,
		AttrAgentOutcome, AttrCoverage, AttrLossy, EventDNS, EventTCPPeer,
	} {
		if !names[a] {
			t.Errorf("attribute %q is not in DESIGN.md section 6", a)
		}
	}
	if !names[AttrEvidencePrefix+"<kind>.<field>"] {
		t.Errorf("DESIGN.md section 6 must name %s<kind>.<field>", AttrEvidencePrefix)
	}
	for _, k := range verdict.AllKinds {
		if !names[string(k)] {
			t.Errorf("verdict %q is not in DESIGN.md section 6", k)
		}
	}
	for _, o := range []agentclient.Outcome{
		agentclient.OutcomeOK, agentclient.OutcomeTimeout, agentclient.OutcomeError,
		agentclient.OutcomeBadStatus, agentclient.OutcomeBadBody, agentclient.OutcomeNoEndpoint,
	} {
		if !names[string(o)] {
			t.Errorf("agent outcome %q is not in DESIGN.md section 6", o)
		}
	}
}

func TestEvidenceJSONFieldsMatchDesign(t *testing.T) {
	names := designSection6(t)
	var walk func(reflect.Type)
	walk = func(typ reflect.Type) {
		for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct {
			return
		}
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")[0]
			if tag == "" {
				t.Errorf("%s.%s has no json tag", typ.Name(), f.Name)
				continue
			}
			if !names[tag] {
				t.Errorf("JSON field %q (%s.%s) is not in DESIGN.md section 6", tag, typ.Name(), f.Name)
			}
			walk(f.Type)
		}
	}
	walk(reflect.TypeOf(evidence.Response{}))
}

// Every lantern.evidence.<kind>.<field> written must use a DESIGN.md kind and field.
func TestWrittenEvidenceAttributesMatchDesign(t *testing.T) {
	names := designSection6(t)
	b, err := os.ReadFile(filepath.Join("testdata", "evidence.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ev evidence.Response
	if err := json.Unmarshal(b, &ev); err != nil {
		t.Fatal(err)
	}
	s := ptrace.NewSpan()
	writeAttributes(s, verdict.Verdict{Kind: verdict.Unknown}, &ev, 1, agentclient.OutcomeOK, true)
	n := 0
	for k := range s.Attributes().All() {
		if !strings.HasPrefix(k, AttrEvidencePrefix) || k == AttrCoverage || k == AttrLossy {
			continue
		}
		n++
		if !names[k] {
			parts := strings.SplitN(strings.TrimPrefix(k, AttrEvidencePrefix), ".", 2)
			if len(parts) != 2 || !names[parts[0]] || !names[parts[1]] {
				t.Errorf("attribute %q does not use a DESIGN.md kind and field", k)
			}
		}
	}
	if n == 0 {
		t.Fatal("no evidence attributes written")
	}
}
