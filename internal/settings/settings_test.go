package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingFileGivesDefaults(t *testing.T) {
	s, recovered, err := Open(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil || recovered {
		t.Fatalf("err=%v recovered=%v", err, recovered)
	}
	if s.Get() != Defaults() {
		t.Fatalf("got %+v", s.Get())
	}
}

func TestRoundTripAndClamp(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	s, _, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetTheme(ThemeDark); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWindow(Window{X: 10, Y: 20, Width: 300, Height: 100}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTheme("purple"); err == nil {
		t.Fatal("invalid theme accepted")
	}
	s2, _, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	got := s2.Get()
	if got.Theme != ThemeDark || got.Window.Width != MinWidth || got.Window.Height != MinHeight || !got.Window.Saved || got.Window.X != 10 {
		t.Fatalf("got %+v", got)
	}
}

func TestCorruptFileIsMovedAsideNotFatal(t *testing.T) {
	for name, content := range map[string]string{
		"not json":      "{{{",
		"unknown field": `{"version":1,"theme":"dark","window":{},"evil":true}`,
		"bad theme":     `{"version":1,"theme":"neon","window":{}}`,
		"bad version":   `{"version":9,"theme":"dark","window":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "settings.json")
			if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			s, recovered, err := Open(p)
			if err != nil || !recovered || s.Get() != Defaults() {
				t.Fatalf("err=%v recovered=%v got=%+v", err, recovered, s.Get())
			}
			if _, err := os.Stat(p + ".corrupt"); err != nil {
				t.Fatal("corrupt file should be kept for inspection")
			}
		})
	}
}

func TestAbsurdPositionFallsBackToCenter(t *testing.T) {
	w := clampWindow(Window{Saved: true, X: 99999999, Y: 0, Width: 2000, Height: 1000})
	if w.Saved {
		t.Fatal("absurd position should disable restore")
	}
}
