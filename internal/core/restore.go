package core

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Snapshot contains no credentials, terminal data or task bodies. Authentication
// is loaded separately from the corresponding private connection records.
type Snapshot struct {
	Version   int            `json:"version"`
	Instance  string         `json:"instance"`
	Name      string         `json:"name"`
	NextID    uint64         `json:"next_id"`
	NextTask  uint64         `json:"next_task"`
	NextShell uint64         `json:"next_shell"`
	Sessions  []SavedSession `json:"sessions"`
}

type SavedSession struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Config     Config `json:"config"`
	Epoch      uint64 `json:"epoch"`
	NextTunnel uint64 `json:"next_tunnel"`
}

type snapshotSink interface{ SaveSnapshot(Snapshot) }

// Manager.mu held, no session lock held. The sink only queues the latest
// snapshot. In particular, a disk stall must never block a transport reader.
func (m *Manager) checkpointLocked() {
	sink, ok := m.connections.(snapshotSink)
	if !ok || m.shutdown || m.nextID == 0 {
		return
	}
	snap := Snapshot{Version: 1, Instance: m.instanceID, Name: m.instanceName, NextID: m.nextID, NextTask: m.nextTask, NextShell: m.nextShell}
	for _, s := range m.sessions {
		s.mu.Lock()
		if !s.disposed {
			snap.Sessions = append(snap.Sessions, SavedSession{ID: s.id, Name: s.name, Config: s.config, Epoch: s.epoch, NextTunnel: s.nextTunnel})
		}
		s.mu.Unlock()
	}
	sink.SaveSnapshot(snap)
}

func (m *Manager) checkpoint() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.checkpointLocked()
}

func (m *Manager) Empty() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions) == 0 && m.opening == 0 && len(m.pending) == 0
}

// Shutdown releases process resources while preserving the last retained set.
// An explicit close_all, in contrast, clears the restore set too.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	if m.shutdown {
		m.mu.Unlock()
		return
	}
	m.checkpointLocked()
	m.shutdown = true
	m.mu.Unlock()
	m.CloseAll()
}

func (e ConnectionEndpoint) jump() SSHJump {
	return SSHJump{Host: e.Host, Port: e.Port, Username: e.Username, Password: e.Password, Keyfile: e.Keyfile, KnownHosts: e.KnownHosts, HostKey: e.HostKey, Insecure: e.Insecure}
}

// RestoredManager builds a detached, fully validated manager before publishing
// anything. It never dials, reads a key file or emits a terminal input.
func RestoredManager(snap Snapshot, records map[string]ConnectionRecord) (*Manager, error) {
	invalid := errors.New("invalid or incomplete instance restore data")
	const maxCounter = 1<<53 - 1
	if snap.Version != 1 || snap.Instance == "" || len(snap.Sessions) > MaxSessions || snap.NextID > maxCounter || snap.NextTask > maxCounter || snap.NextShell > maxCounter {
		return nil, invalid
	}
	if len(snap.Sessions) == 0 {
		return nil, errors.New("no retained sessions to restore")
	}
	m := NewManager()
	m.instanceID = snap.Instance
	m.nextID, m.nextTask, m.nextShell = snap.NextID, snap.NextTask, snap.NextShell
	if snap.Name != "" {
		if _, err := m.RenameInstance(snap.Name); err != nil {
			return nil, invalid
		}
	}
	m.instanceNamingPrompted = true
	for _, saved := range snap.Sessions {
		r, ok := records[saved.ID]
		if !ok || r.Version != 1 || r.Instance != snap.Instance || r.Session != saved.ID || r.Manual || len(r.SSHJumps) > 8 || m.sessions[saved.ID] != nil || saved.Epoch == 0 || saved.Epoch >= maxCounter || saved.NextTunnel > maxCounter {
			return nil, invalid
		}
		n, err := strconv.ParseUint(strings.TrimPrefix(saved.ID, "s"), 10, 64)
		if err != nil || n == 0 || n > snap.NextID || fmt.Sprintf("s%d", n) != saved.ID || m.sessionNames[saved.Name] != "" {
			return nil, invalid
		}
		cfg, err := applyConfig(saved.Config, nil, false)
		if err != nil {
			return nil, invalid
		}
		o := r.Target.jump().options()
		o.Mode, o.Protocol, o.Name = r.Mode, r.Protocol, saved.Name
		for _, j := range r.SSHJumps {
			o.SSHJumps = append(o.SSHJumps, j.jump())
		}
		if o.validateRoute() != nil || (o.Protocol == "ssh" && (o.Username == "" || (o.Password == "" && o.Keyfile == ""))) {
			return nil, invalid
		}
		if saved.Name != "" {
			m.sessionNames[saved.Name] = saved.ID
		}
		m.sessions[saved.ID] = &Session{id: saved.ID, name: saved.Name, mode: r.Mode, protocol: r.Protocol, config: cfg, options: o, epoch: saved.Epoch + 1, nextTunnel: saved.NextTunnel,
			notify: make(chan struct{}, 1), done: make(chan struct{}), last: time.Now(), lastUse: time.Now()}
	}
	return m, nil
}

// StartRestored is called once after installing the sinks and before serving.
func (m *Manager) StartRestored() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.events != nil && m.instanceName != "" {
		m.events.Emit(Event{Kind: "instance", Name: m.instanceName, Time: time.Now().UTC()})
	}
	for _, s := range m.sessions {
		s.events = m.events
		s.disconnectWith("restored", "")
		go m.watch(s)
	}
	m.checkpointLocked()
}
