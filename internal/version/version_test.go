package version

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestVersionMatchesBuildConfig keeps the version shown in the app (About page, exports,
// User-Agent) in step with the installer metadata and the frontend package.
func TestVersionMatchesBuildConfig(t *testing.T) {
	cfg, err := os.ReadFile("../../build/config.yml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^  version: "([^"]+)"`).FindSubmatch(cfg)
	if m == nil {
		t.Fatal("info.version not found in build/config.yml")
	}
	if got := string(m[1]); got != Version {
		t.Fatalf("version.Version = %q, build/config.yml info.version = %q", Version, got)
	}

	raw, err := os.ReadFile("../../frontend/package.json")
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &pkg); err != nil {
		t.Fatal(err)
	}
	if pkg.Version != Version {
		t.Fatalf("version.Version = %q, frontend/package.json version = %q", Version, pkg.Version)
	}
}

func TestUserAgentHasNoPersonalData(t *testing.T) {
	ua := UserAgent()
	if !strings.HasPrefix(ua, Name+"/"+Version+" ") || strings.ContainsAny(ua, "@") {
		t.Fatalf("unexpected User-Agent %q", ua)
	}
}
