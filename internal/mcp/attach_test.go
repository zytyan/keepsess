package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zytyan/keepsess/internal/core"
)

func TestAttachLifecycleAndSharedState(t *testing.T) {
	dir := t.TempDir()
	mgr := core.NewManager()
	defer mgr.CloseAll()
	srv := &Server{Manager: mgr}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	al, err := srv.StartAttach(ctx, dir)
	if err != nil {
		t.Fatalf("StartAttach: %v", err)
	}

	st, err := os.Stat(al.Path())
	if err != nil {
		t.Fatalf("stat descriptor: %v", err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		t.Fatalf("descriptor mode = %o, want 0600", st.Mode().Perm())
	}

	raw, err := os.ReadFile(al.Path())
	if err != nil {
		t.Fatalf("read descriptor: %v", err)
	}
	var desc AttachDescriptor
	if err := json.Unmarshal(raw, &desc); err != nil {
		t.Fatalf("unmarshal descriptor: %v", err)
	}
	if desc.Protocol != AttachProtocol || desc.InstanceID != mgr.InstanceID() || len(desc.Token) != 64 || desc.Address == "" {
		t.Fatalf("unexpected descriptor: %+v", desc)
	}

	// Reject bad token.
	badConn, err := net.DialTimeout("tcp", desc.Address, 2*time.Second)
	if err != nil {
		t.Fatalf("dial bad: %v", err)
	}
	_, _ = badConn.Write([]byte(`{"auth":"wrong"}` + "\n"))
	line, err := bufio.NewReader(badConn).ReadString('\n')
	_ = badConn.Close()
	if err != nil || !strings.Contains(line, `"ok":false`) {
		t.Fatalf("expected unauthorized response, got %q err=%v", line, err)
	}

	// Authenticate and share Manager state with host.
	conn, err := net.DialTimeout("tcp", desc.Address, 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	r := bufio.NewReader(conn)
	authLine, _ := json.Marshal(map[string]string{"auth": desc.Token})
	if _, err := conn.Write(append(authLine, '\n')); err != nil {
		t.Fatalf("write auth: %v", err)
	}
	ackLine, err := r.ReadString('\n')
	if err != nil || !strings.Contains(ackLine, `"ok":true`) {
		t.Fatalf("unexpected auth ack: %q err=%v", ackLine, err)
	}

	// Send initialize and configure(instance_name=...) over the attached TCP connection.
	if _, err := conn.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}` + "\n")); err != nil {
		t.Fatalf("write init: %v", err)
	}
	initReply, err := r.ReadString('\n')
	if err != nil || !strings.Contains(initReply, desc.InstanceID) {
		t.Fatalf("unexpected init reply: %q err=%v", initReply, err)
	}
	if strings.Contains(initReply, desc.Token) {
		t.Fatalf("attach token must never appear in initialize response")
	}

	if _, err := conn.Write([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"configure","arguments":{"instance_name":"bios-debug"}}}` + "\n")); err != nil {
		t.Fatalf("write configure: %v", err)
	}
	cfgReply, err := r.ReadString('\n')
	if err != nil || !strings.Contains(cfgReply, `"bios-debug"`) {
		t.Fatalf("unexpected configure reply: %q err=%v", cfgReply, err)
	}

	// Disconnect attached client: host Manager must stay alive and keep state.
	_ = conn.Close()
	if got := mgr.InstanceName(); got != "bios-debug" {
		t.Fatalf("host manager instance_name = %q, want bios-debug", got)
	}

	// Close listener: descriptor file must be removed.
	if err := al.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(al.Path()); !os.IsNotExist(err) {
		t.Fatalf("expected descriptor removed after Close, err=%v", err)
	}
}

func TestAttachMaxClients(t *testing.T) {
	dir := t.TempDir()
	mgr := core.NewManager()
	defer mgr.CloseAll()
	srv := &Server{Manager: mgr}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	al, err := srv.StartAttach(ctx, dir)
	if err != nil {
		t.Fatalf("StartAttach: %v", err)
	}
	defer al.Close()

	raw, _ := os.ReadFile(al.Path())
	var desc AttachDescriptor
	_ = json.Unmarshal(raw, &desc)

	var held []net.Conn
	defer func() {
		for _, c := range held {
			_ = c.Close()
		}
	}()
	authLine, _ := json.Marshal(map[string]string{"auth": desc.Token})
	for i := 0; i < MaxAttachClients; i++ {
		c, err := net.DialTimeout("tcp", desc.Address, 2*time.Second)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		_, _ = c.Write(append(authLine, '\n'))
		line, err := bufio.NewReader(c).ReadString('\n')
		if err != nil || !strings.Contains(line, `"ok":true`) {
			t.Fatalf("client %d auth failed: %q err=%v", i, line, err)
		}
		held = append(held, c)
	}

	extra, err := net.DialTimeout("tcp", desc.Address, 2*time.Second)
	if err != nil {
		t.Fatalf("dial extra: %v", err)
	}
	defer extra.Close()
	line, err := bufio.NewReader(extra).ReadString('\n')
	if err != nil || !strings.Contains(line, "too many attached clients") {
		t.Fatalf("expected capacity rejection, got %q err=%v", line, err)
	}
}
