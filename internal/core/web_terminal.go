package core

import (
	"context"
	"errors"
	"strings"
	"time"
)

type webTerminalKey struct{}

// WebCapabilities is an additive daemon contract, independent of MCP discovery.
func (m *Manager) WebCapabilities() []string {
	return []string{"web_shell.v1", "web_resize.v1", "web_end.v1", "web_session_open.v1", "web_session_input.v1", "web_session_resize.v1", "web_session_end.v1"}
}

// WebOperate never consumes output, reconnects a session or replays application input.
func (m *Manager) WebOperate(ctx context.Context, kind string, r Request) (Result, error) {
	ctx = context.WithValue(ctx, webTerminalKey{}, kind)
	webSession := strings.HasPrefix(kind, "web_session_")
	if webSession && r.Handle != "" {
		return Result{InputState: "not_sent"}, errors.New("human sessions require session only")
	}
	if kind == "web_shell" || kind == "web_session_open" {
		no := false
		if r.Session == "" {
			return Result{}, errors.New("source session required")
		}
		v, err := m.Operate(ctx, "exec", Request{Session: r.Session, Command: "exec bash -il", Login: &no, Interactive: true, PTY: true, CollectOutput: &no})
		if webSession {
			v = shellResult(v)
		}
		return v, err
	}
	if webSession {
		r.Handle, r.Session = r.Session, ""
		if kind == "web_session_input" {
			no := false
			v, err := m.taskInput(ctx, "send_text", Request{Handle: r.Handle, Data: r.Data, CollectOutput: &no})
			return shellResult(v), err
		}
	}
	t, err := m.lookupTask(r.Handle, webSession)
	if err != nil {
		return Result{InputState: "not_sent"}, err
	}
	defer t.session.touch(-1)
	defer t.out.touch(-1)
	t.out.mu.Lock()
	human, pty, ch, running := t.out.origin == "human", t.out.pty, t.channel, t.out.state == "running"
	t.out.mu.Unlock()
	if !human {
		return Result{InputState: "not_sent"}, errors.New("not a human terminal; nothing sent")
	}
	if kind == "web_end" || kind == "web_session_end" {
		signal := t.sendSignal(ctx, "TERM")
		v := t.out.status()
		v.Signal = signal
		if webSession {
			v = shellResult(v)
		}
		return v, nil
	}
	if (kind != "web_resize" && kind != "web_session_resize") || r.Columns < 10 || r.Columns > 1000 || r.Rows < 3 || r.Rows > 500 {
		return Result{InputState: "not_sent"}, errors.New("invalid terminal dimensions or operation")
	}
	resize, ok := ch.(interface{ WindowChange(int, int) error })
	if !ok || !pty || !running {
		return Result{InputState: "not_sent"}, errors.New("PTY unavailable")
	}
	if !t.signalMu.TryLock() {
		return Result{InputState: "not_sent"}, errors.New("busy: terminal control write")
	}
	defer t.signalMu.Unlock()
	s := t.session
	if !s.writeMu.TryRLock() {
		return Result{InputState: "not_sent"}, errors.New("busy: configure or reconnect")
	}
	defer s.writeMu.RUnlock()
	s.mu.Lock()
	guard, unavailable := s.config.ReadOnly, !s.connected || s.disposed || s.reconnecting
	s.mu.Unlock()
	if guard || unavailable {
		return Result{InputState: "not_sent"}, errors.New("read_only or disconnected; nothing sent")
	}
	if ctx.Err() != nil {
		return Result{InputState: "not_sent"}, ctx.Err()
	}
	done := make(chan error, 1)
	go func() { done <- resize.WindowChange(r.Rows, r.Columns) }()
	timer := time.NewTimer(SignalLimit)
	defer timer.Stop()
	v := Result{Handle: r.Handle, InputState: "sent"}
	select {
	case err = <-done:
		if err != nil {
			v.InputState = "unknown"
			v.Error = err.Error()
		}
	case <-timer.C:
		v.InputState = "unknown"
		v.Error = "PTY resize timeout; shared transport closed; task outcomes unknown"
		s.disconnect(v.Error)
	case <-ctx.Done():
		v.InputState = "unknown"
		v.Error = "PTY resize cancelled; shared transport closed; task outcomes unknown"
		s.disconnect(v.Error)
	}
	if webSession {
		v = shellResult(v)
	}
	return v, nil
}

func shellResult(v Result) Result {
	v.Session, v.Handle = v.Handle, ""
	v.Connected = v.Connected && v.State == "running"
	return v
}
