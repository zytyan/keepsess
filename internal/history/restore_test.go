package history

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/zytyan/keepsess/internal/core"
	"github.com/zytyan/keepsess/internal/testutil"
)

func TestRestoreSSHRetainsHistoryAndGuards(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	first := core.NewManager()
	id := first.InstanceID()
	store, err := Open(root, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	first.SetEventSink(store)
	defer store.Close()
	defer first.Shutdown()
	addr, key := testutil.SSH(t)
	host, port, _ := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(port)
	opts := core.Options{Protocol: "ssh", Mode: "exec", Host: host, Port: n, HostKey: key, Username: "user", Password: "password-fixture", KeyPassphrase: "never-save"}
	jump, jumpKey, stats := testutil.SSHJump(t, addr, false)
	jHost, jPort, _ := net.SplitHostPort(jump)
	jN, _ := strconv.Atoi(jPort)
	opts.SSHJumps = []core.SSHJump{{Host: jHost, Port: jN, HostKey: jumpKey, Username: "jump-user", Password: "jump-secret", KeyPassphrase: "never-save-jump"}}
	for range 2 {
		if _, err = first.Connect(ctx, opts); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = first.Close("s2"); err != nil {
		t.Fatal(err)
	}
	if _, err = first.RenameInstance("checks"); err != nil {
		t.Fatal(err)
	}
	if err = store.RenameHumanInstance(id, "human"); err != nil {
		t.Fatal(err)
	}
	if _, err = first.RenameSession("s1", "build"); err != nil {
		t.Fatal(err)
	}
	if v, e := first.Operate(ctx, "exec", core.Request{Command: "both"}); e != nil || !strings.Contains(v.Output, "stdout") {
		t.Fatal(v, e)
	}
	if _, err = first.Configure("build", core.ConfigPatch{"read_only": json.RawMessage("true")}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = Resume(ctx, root, id, 0); err == nil {
		t.Fatal("accepted a second writer")
	}
	first.Shutdown()
	store.Close()
	before := store.Status().WrittenSeq
	data, err := os.ReadFile(filepath.Join(root, id, "restore.json"))
	if err != nil || strings.Contains(string(data), "jump-secret") || strings.Contains(string(data), "password-fixture") || strings.Contains(string(data), "never-save") {
		t.Fatal("snapshot missing or leaked secrets")
	}
	// Simulate the writer being killed with a lagging counter snapshot.
	var behind core.Snapshot
	if err = json.Unmarshal(data, &behind); err != nil {
		t.Fatal(err)
	}
	behind.NextID, behind.NextTask = 1, 0
	if err = writeJSON(filepath.Join(root, id, "restore.json"), behind); err != nil {
		t.Fatal(err)
	}
	view, _ := View(root, "viewer")
	defer view.Close()
	if err = view.Rebuild(id); err != nil {
		t.Fatal(err)
	}
	resumed, m, err := Resume(ctx, root, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	defer m.Shutdown()
	m.SetEventSink(resumed)
	m.StartRestored()
	if _, _, err = Resume(ctx, root, id, 0); err == nil {
		t.Fatal("lost exclusive ownership")
	}
	if stats.Forwards.Load() != 2 {
		t.Fatal("restore opened a forwarding channel")
	}
	got := m.List()
	if m.InstanceID() != id || m.InstanceName() != "checks" || len(got) != 1 || got[0].Session != "s1" || got[0].Name != "build" || got[0].Connected || got[0].NextAction != "reconnect" {
		t.Fatal(got)
	}
	if tasks, e := m.TaskList(""); e != nil || len(tasks) != 0 {
		t.Fatal(tasks, e)
	}
	if cfg, e := m.GetConfig("build"); e != nil || !cfg.Config.ReadOnly {
		t.Fatal(cfg, e)
	}
	if v, e := m.Reconnect(ctx, "build"); e != nil || !v.Connected {
		t.Fatal(v, e)
	}
	if v, e := m.Operate(ctx, "exec", core.Request{Command: "both"}); e != nil || v.InputState != "not_sent" {
		t.Fatal(v, e)
	}
	if _, err = m.Configure("s1", core.ConfigPatch{"read_only": json.RawMessage("false")}); err != nil {
		t.Fatal(err)
	}
	if v, e := m.Operate(ctx, "exec", core.Request{Command: "both"}); e != nil || !strings.Contains(v.Output, "stderr") {
		t.Fatal(v, e)
	}
	if tasks, e := m.TaskList(""); e != nil || len(tasks) != 1 || tasks[0].Handle != "task2" {
		t.Fatal(tasks, e)
	}
	if v, e := m.Connect(ctx, opts); e != nil || v.Session != "s3" {
		t.Fatal(v, e)
	}
	m.Shutdown()
	resumed.Close()
	if resumed.Status().Error != "" || resumed.Status().WrittenSeq <= before {
		t.Fatal(resumed.Status())
	}
	if list, e := resumed.Instances(); e != nil || len(list) != 1 || list[0].HumanName != "human" || list[0].Name != "checks" {
		t.Fatal(list, e)
	}
	page, err := view.Read(id, before, 128)
	if err != nil || len(page.Events) < 2 || page.Events[0].Seq != before+1 || page.Events[1].Status.DisconnectReason != "restored" {
		t.Fatal(page, err)
	}
	rows, _, err := view.Catalog(id, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Event.Handle == "task2" {
			return
		}
	}
	t.Fatal("cached archive omitted new tasks")
}

func TestRestoreValidatesBeforeTakingOwnership(t *testing.T) {
	root := t.TempDir()
	const id = "old"
	store, err := Open(root, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.RecordConnection(connectionFixture(id, "s1", "ssh")); err != nil {
		t.Fatal(err)
	}
	store.Close()
	for _, bad := range []string{"", "../old", "unknown", id} {
		if _, _, e := Resume(context.Background(), root, bad, 0); e == nil {
			t.Fatal("accepted invalid or legacy archive", bad)
		}
	}
	snap := core.Snapshot{Version: 1, Instance: id, NextID: 2, Sessions: []core.SavedSession{{ID: "s1", Epoch: 1, Config: core.DefaultConfig("ssh")}, {ID: "s2", Epoch: 1, Config: core.DefaultConfig("ssh")}}}
	path := filepath.Join(root, id, "restore.json")
	if err = writeJSON(path, snap); err != nil {
		t.Fatal(err)
	}
	if _, _, e := Resume(context.Background(), root, id, 0); e == nil {
		t.Fatal("accepted partial instance")
	}
	snap.Sessions = snap.Sessions[:1]
	if err = writeJSON(path, snap); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, e := Resume(ctx, root, id, 0); e == nil {
		t.Fatal("accepted cancelled restore")
	}
	restored, m, err := Resume(context.Background(), root, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	m.SetConnectionSink(restored)
	m.StartRestored()
	m.CloseAll()
	restored.Close()
	if _, _, e := Resume(context.Background(), root, id, 0); e == nil {
		t.Fatal("resurrected explicitly released sessions")
	}
}
