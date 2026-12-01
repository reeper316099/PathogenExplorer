package opener

import (
	"errors"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	ok := []string{
		"https://www.ncbi.nlm.nih.gov/Taxonomy/Browser/wwwtax.cgi?id=562",
		"https://medlineplus.gov/tuberculosis.html",
		"https://EN.wikipedia.org/wiki/Toxoplasma_gondii",
		"https://www.who.int:443/news-room",
	}
	bad := []string{
		"",
		"http://www.cdc.gov/",
		"javascript:alert(1)",
		"file:///etc/passwd",
		"https://evil.example/",
		"https://www.cdc.gov.evil.example/",
		"https://cdc.gov/",
		"https://user:pw@www.cdc.gov/",
		"https://www.cdc.gov:8443/",
		"https://www.cdc.gov/" + strings.Repeat("a", 3000),
		"//www.cdc.gov/",
	}
	for _, u := range ok {
		if _, err := Validate(u); err != nil {
			t.Errorf("%q should be allowed: %v", u, err)
		}
	}
	for _, u := range bad {
		if _, err := Validate(u); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%q should be rejected, got %v", u, err)
		}
	}
}

func TestOpenOnlyCallsBrowserForAllowedLinks(t *testing.T) {
	var opened []string
	o := New(func(u string) error { opened = append(opened, u); return nil })
	if err := o.Open("https://evil.example/"); err == nil {
		t.Fatal("expected rejection")
	}
	if err := o.Open("https://www.who.int/"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != "https://www.who.int/" {
		t.Fatalf("opened %v", opened)
	}
	failing := New(func(string) error { return errors.New("no browser") })
	if err := failing.Open("https://www.who.int/"); err == nil {
		t.Fatal("browser failure must be reported")
	}
}
