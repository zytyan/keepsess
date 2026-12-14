package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/zytyan/keepsess/internal/core"
	"github.com/zytyan/keepsess/internal/daemon"
	"github.com/zytyan/keepsess/internal/history"
	"github.com/zytyan/keepsess/internal/mcp"
	"github.com/zytyan/keepsess/internal/settings"
	"github.com/zytyan/keepsess/internal/web"
)

func TestRestoreRebindsWebAndKeepsOneInstance(t *testing.T) {
	cfg, err := settings.LoadHome(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg.Web.Listen = "127.0.0.1:0"
	const prior = "Old123"
	st, err := history.Open(cfg.History.Dir, prior, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.Emit(core.Event{Kind: "instance", Name: "original"})
	if err = st.RenameHumanInstance(prior, "human"); err != nil {
		t.Fatal(err)
	}
	if err = st.RecordConnection(core.ConnectionRecord{Version: 1, Instance: prior, Session: "s1", Protocol: "telnet", Mode: "stream", Target: core.ConnectionEndpoint{Host: "127.0.0.1", Port: 23}}); err != nil {
		t.Fatal(err)
	}
	st.SaveSnapshot(core.Snapshot{Version: 1, Instance: prior, Name: "original", NextID: 1, Sessions: []core.SavedSession{{ID: "s1", Config: core.DefaultConfig("telnet"), Epoch: 1}}})
	st.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	oldLaunch := launchDaemon
	done := make(chan error, 1)
	launchDaemon = func(c settings.Config) error { go func() { done <- daemon.Run(ctx, c) }(); return nil }
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("daemon did not stop")
		}
		launchDaemon = oldLaunch
	}()
	s := &mcp.Server{Manager: core.NewManager()}
	o := &serviceOwner{ctx: ctx, cfg: cfg, server: s, errout: io.Discard}
	o.start()
	defer o.close()
	fresh := s.Manager.InstanceID()
	if err = o.restore(ctx, "../bad"); err == nil || s.Manager.InstanceID() != fresh {
		t.Fatal("invalid restore changed identity")
	}
	if err = o.restore(ctx, prior); err != nil {
		t.Fatal(err)
	}
	info := s.WebInfo().(web.Info)
	if !info.Enabled || info.InstanceID != prior || s.Manager.InstanceID() != prior {
		t.Fatal(info)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", info.URL+"api/instances", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var list []history.Instance
	if err = json.NewDecoder(res.Body).Decode(&list); err != nil || len(list) != 1 || list[0].ID != prior || !list[0].Current || list[0].HumanName != "human" || list[0].Name != "original" {
		t.Fatal(list, err)
	}
}
