package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zytyan/keepsess/internal/settings"
)

func TestAppearanceAPIIsReadOnly(t *testing.T) {
	home := t.TempDir()
	const config = "[web.appearance]\nenabled = false\nrules = []\n"
	path := filepath.Join(home, ".keepsess.toml")
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	s, _, _ := setup(t, Options{Listen: "127.0.0.1:0", BasePath: "/console/", SettingsHome: home})
	url := s.Info().URL + "api/appearance"
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct {
		Appearance *settings.Appearance
		Defaults   *settings.Appearance
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || body.Appearance == nil || body.Appearance.Enabled || body.Defaults == nil || !body.Defaults.Enabled {
		t.Fatal(res.StatusCode, body)
	}
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(`{"enabled":true,"rules":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", strings.TrimSuffix(s.Info().URL, "/console/"))
	req.Header.Set("Content-Type", "application/json")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got, err := os.ReadFile(path)
	if err != nil || res.StatusCode != http.StatusMethodNotAllowed || string(got) != config {
		t.Fatal("appearance POST must leave configuration intact", res.StatusCode, err)
	}
}
