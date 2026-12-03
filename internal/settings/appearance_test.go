package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAppearanceFromConfig(t *testing.T) {
	home := t.TempDir()
	defaults, err := LoadHome(home)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".keepsess.toml")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("[web.appearance]\nenabled = false\nrules = []\n")
	cfg, err := LoadHome(home)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Web.Appearance.Enabled || len(cfg.Web.Appearance.Rules) != 0 || cfg.Fingerprint() != defaults.Fingerprint() {
		t.Fatal("appearance settings or daemon identity changed unexpectedly", cfg.Web.Appearance)
	}
	write("[[web.appearance.rules]]\nname='test'\npattern='hello'\nforeground='red'\n")
	if _, err := LoadHome(home); err == nil {
		t.Fatal("invalid color accepted")
	}
}
