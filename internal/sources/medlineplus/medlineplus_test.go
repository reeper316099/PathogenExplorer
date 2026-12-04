package medlineplus

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
)

const tbLike = `<h3>What is X?</h3><p>X is a <a href="https://medlineplus.gov/a.html">bacterial disease</a> that usually attacks the lungs.</p>
<p>About 10 million people get it each year.</p><p>Third paragraph.</p>
<h3>What is the treatment for X?</h3><p>The treatment for both inactive X infection and X disease is antibiotics. To make sure you get rid of all the germs, follow the directions.</p>
<p>For active disease, you usually need to take medicines for four, six, or nine months.</p>
<script>alert(1)</script>`

// feed wraps one entry in the Connect JSON envelope.
func feed(title, link, summary string) []byte {
	b, err := json.Marshal(map[string]any{"feed": map[string]any{"entry": []any{map[string]any{
		"title": map[string]string{"_value": title}, "link": []any{map[string]string{"href": link}},
		"summary": map[string]string{"_value": summary}}}}})
	if err != nil {
		panic(err)
	}
	return b
}

func TestParseKeepsSafeTextOnly(t *testing.T) {
	topics, err := Parse(diag.New(""), "u", feed("X", "https://medlineplus.gov/x.html", tbLike))
	if err != nil || len(topics) != 1 {
		t.Fatalf("parse: %v %v", topics, err)
	}
	tp := topics[0]
	if len(tp.Overview) != 2 || !strings.HasPrefix(tp.Overview[0], "X is a bacterial disease") {
		t.Fatalf("overview should be the first two paragraphs as plain text: %q", tp.Overview)
	}
	for _, p := range tp.Overview {
		if strings.ContainsAny(p, "<>") {
			t.Fatal("markup leaked into text")
		}
	}
	if tp.TreatmentLead != "The treatment for both inactive X infection and X disease is antibiotics." {
		t.Fatalf("treatment lead = %q", tp.TreatmentLead)
	}
	if strings.Contains(strings.Join(tp.Overview, " ")+tp.TreatmentLead, "months") {
		t.Fatal("durations must never be kept")
	}
}

func TestUnsafeTreatmentLeadIsDropped(t *testing.T) {
	html := `<h3>How is it treated?</h3><p>Take 500 mg twice daily for 7 days. Then stop.</p>`
	topics, err := Parse(diag.New(""), "u", feed("Y", "https://medlineplus.gov/y.html", html))
	if err != nil {
		t.Fatal(err)
	}
	if topics[0].TreatmentLead != "" {
		t.Fatalf("dose sentence must be dropped, got %q", topics[0].TreatmentLead)
	}
}

func TestGeneralTopicAndBadLinks(t *testing.T) {
	topics, err := Parse(diag.New(""), "u", feed("Parasitic Diseases", "https://medlineplus.gov/parasiticdiseases.html", "<p>Parasites are living things.</p>"))
	if err != nil || !topics[0].IsGeneral {
		t.Fatalf("general topic should be flagged: %+v %v", topics, err)
	}
	if _, err := Parse(diag.New(""), "u", feed("Z", "https://evil.example/z", "<p>x</p>")); err == nil {
		t.Fatal("links outside medlineplus.gov must be rejected as schema drift")
	}
}

func TestConnectURLRejectsMalformedCodes(t *testing.T) {
	if ConnectURL("A15.0") == "" {
		t.Fatal("valid code rejected")
	}
	for _, bad := range []string{"", "a15.0", "A15.0&x=1", "15.0", "A15.00000", "A15.0 "} {
		if ConnectURL(bad) != "" {
			t.Errorf("code %q should be rejected", bad)
		}
	}
}

// TestParseKeepsMedlinePlusEntriesAndSkipsOtherSites mirrors a real response (ICD-10-CM A05.1):
// a related page on another NIH site must not make the whole answer count as broken.
func TestParseKeepsMedlinePlusEntriesAndSkipsOtherSites(t *testing.T) {
	body := []byte(`{"feed":{"entry":[
	 {"title":{"_value":"Botulism"},"link":[{"href":"https://medlineplus.gov/botulism.html"}],"summary":{"_value":"<p>Botulism is an illness.</p>"}},
	 {"title":{"_value":"Food Poisoning"},"link":[{"href":"https://www.niddk.nih.gov/health-information/x"}],"summary":{"_value":"<p>Other site.</p>"}}]}}`)
	topics, err := Parse(nil, "https://connect.medlineplus.gov/service?x", body)
	if err != nil {
		t.Fatal(err)
	}
	if len(topics) != 1 || topics[0].Title != "Botulism" {
		t.Fatalf("topics = %+v", topics)
	}
}
