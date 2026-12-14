package history

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zytyan/keepsess/internal/core"
)

const snapshotLimit = 2 << 20

// Coalesce metadata changes independently of the terminal history queue.
// This also runs with Web disabled. Only the writer goroutine touches disk.
func (s *Store) SaveSnapshot(snapshot core.Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.view || snapshot.Instance != s.instance {
		return
	}
	s.snapshot = &snapshot
	select {
	case s.snapshotWake <- struct{}{}:
	default:
	}
}

func (s *Store) flushSnapshot() {
	s.mu.Lock()
	snap := s.snapshot
	s.snapshot = nil
	s.mu.Unlock()
	if snap == nil {
		return
	}
	dir := filepath.Join(s.root, s.instance)
	b, err := json.Marshal(snap)
	var previous int64
	if st, e := os.Stat(filepath.Join(dir, "restore.json")); e == nil {
		previous = st.Size()
	}
	delta := int64(len(b)) - previous
	if err == nil && len(b) <= snapshotLimit && (s.maxBytes == 0 || s.used+delta <= s.maxBytes) && writePrivateBytes(dir, "restore.json", b) == nil {
		s.used += delta
		return
	}
	s.mu.Lock()
	s.state.ConnectionError = "Instance restore snapshot could not be saved; check storage capacity and permissions."
	s.mu.Unlock()
}

// Resume holds the same exclusive writer lock from validation through shutdown.
// A failed lookup never creates an archive, opens a socket or replays an event.
func Resume(ctx context.Context, root, id string, maxBytes int64) (*Store, *core.Manager, error) {
	if !validID.MatchString(id) || maxBytes < 0 {
		return nil, nil, errors.New("invalid instance_id or history capacity")
	}
	dir := filepath.Join(root, id)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, nil, errors.New("unknown instance_id in this history directory")
	}
	path := filepath.Join(dir, "owner.lock")
	if f, e := os.Lstat(path); e != nil || !f.Mode().IsRegular() {
		return nil, nil, errors.New("instance has no valid owner lock")
	}
	owner, err := os.OpenFile(path, os.O_RDWR, 0600)
	if err != nil {
		return nil, nil, errors.New("cannot access instance owner lock")
	}
	defer func() {
		if owner != nil {
			owner.Close()
		}
	}()
	if lockOwner(owner) != nil {
		return nil, nil, errors.New("instance already active or locked; use the existing owner, do not replay input")
	}
	var meta Instance
	if privateConnectionRead(filepath.Join(dir, "instance.json"), &meta) != nil || meta.ID != id || meta.HasSessions == nil || !*meta.HasSessions {
		return nil, nil, errors.New("invalid or empty instance archive")
	}
	var snap core.Snapshot
	path = filepath.Join(dir, "restore.json")
	if f, e := os.Lstat(path); e != nil || !f.Mode().IsRegular() {
		return nil, nil, errors.New("no restore snapshot; older archives without saved session settings remain read-only")
	}
	data, err := readSmall(path, snapshotLimit)
	if err != nil || json.Unmarshal(data, &snap) != nil || snap.Instance != id || len(snap.Sessions) > core.MaxSessions {
		return nil, nil, errors.New("invalid instance snapshot")
	}
	view := &Store{root: root, instance: id}
	folder, err := view.connectionDir(id, false)
	if err != nil {
		return nil, nil, errors.New("private connection records unavailable")
	}
	records := make(map[string]core.ConnectionRecord)
	for _, session := range snap.Sessions {
		var r core.ConnectionRecord
		if !connectionSession.MatchString(session.ID) || privateConnectionRead(filepath.Join(folder, session.ID+".json"), &r) != nil {
			return nil, nil, errors.New("missing or invalid private connection record")
		}
		records[session.ID] = r
	}
	state, err := resumeState(ctx, dir, &snap)
	if err != nil {
		return nil, nil, err
	}
	m, err := core.RestoredManager(snap, records)
	if err != nil {
		return nil, nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, nil, err
	}
	store, err := startWriter(ctx, root, id, maxBytes, owner, state, true)
	if err != nil {
		return nil, nil, err
	}
	owner = nil
	return store, m, nil
}

// The periodic state file may lag a process killed between syncs. Inspect only
// the last segment, and always append into a new exclusive segment.
func resumeState(ctx context.Context, dir string, snap *core.Snapshot) (State, error) {
	var state State
	err := privateConnectionRead(filepath.Join(dir, "state.json"), &state)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return State{}, errors.New("invalid archive state")
	}
	if state.ConnectionError != "" {
		return State{}, errors.New("previous connection storage failed; cannot safely restore settings")
	}
	d, err := os.Open(dir)
	if err != nil {
		return State{}, err
	}
	defer d.Close()
	last := ""
	for {
		if err = ctx.Err(); err != nil {
			return State{}, err
		}
		entries, e := d.ReadDir(256)
		for _, entry := range entries {
			name := entry.Name()
			if key, ok := strings.CutSuffix(name, ".meta"); ok {
				// After a crash the journal can be ahead of the last snapshot. Do
				// not allocate another handle whose history is already on disk.
				session, task, _ := strings.Cut(key, "_")
				if sh, ok := strings.CutPrefix(session, "sh"); ok {
					n, _ := strconv.ParseUint(sh, 10, 64)
					snap.NextShell = max(snap.NextShell, n)
				} else if sid, ok := strings.CutPrefix(session, "s"); ok {
					n, _ := strconv.ParseUint(sid, 10, 64)
					snap.NextID = max(snap.NextID, n)
				}
				if handle, ok := strings.CutPrefix(task, "task"); ok {
					n, _ := strconv.ParseUint(handle, 10, 64)
					snap.NextTask = max(snap.NextTask, n)
				}
			}
			if strings.HasSuffix(name, ".jsonl") && name > last {
				if !entry.Type().IsRegular() {
					return State{}, errors.New("invalid history segment")
				}
				last = name
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return State{}, e
		}
	}
	var seq uint64
	if last != "" {
		b, e := readSmall(filepath.Join(dir, last), 12<<20)
		if e != nil || len(b) == 0 || b[len(b)-1] != '\n' {
			return State{}, errors.New("incomplete history segment; restore refused")
		}
		b = b[:len(b)-1]
		var tail struct {
			Instance string `json:"instance"`
			Seq      uint64 `json:"seq"`
		}
		if json.Unmarshal(b[bytes.LastIndexByte(b, '\n')+1:], &tail) != nil || tail.Instance != snap.Instance || tail.Seq == 0 {
			return State{}, errors.New("invalid history tail")
		}
		seq = tail.Seq
	}
	if seq < state.WrittenSeq || seq >= 1<<53 || state.LastSeq > seq || state.LostEvents != 0 || state.Error != "" {
		return State{}, errors.New("history incomplete; restore refused to avoid conflicting offsets")
	}
	state.LastSeq, state.WrittenSeq, state.Recording = seq, seq, true
	return state, nil
}
