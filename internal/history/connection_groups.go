package history

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zytyan/keepsess/internal/core"
)

// PasswordChange is private: values are returned only by the same-origin secrets POST.
type PasswordChange struct {
	Password  string    `json:"password"`
	ChangedAt time.Time `json:"changed_at"`
}
type ConnectionGroup struct {
	currentName bool // Only live records reflect subsequent session renames.
	core.ConnectionRecord
	EditInstance         string             `json:"-"`
	EditSession          string             `json:"-"`
	CanEdit              bool               `json:"can_edit"`
	Key                  string             `json:"key"`
	PasswordHistoryCount int                `json:"password_history_count"`
	PasswordChanges      []PasswordChange   `json:"-"`
	JumpPasswordChanges  [][]PasswordChange `json:"-"`
}
type ConnectionGroupPage struct {
	Items      []ConnectionGroup `json:"items"`
	NextCursor string            `json:"next_cursor,omitempty"`
	Warnings   []string          `json:"warnings,omitempty"`
}

func endpointKey(protocol string, e core.ConnectionEndpoint) string {
	b, _ := json.Marshal([]any{protocol, strings.ToLower(e.Host), e.Port, e.Username})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func ConnectionKey(r core.ConnectionRecord) string { return endpointKey(r.Protocol, r.Target) }
func credentialTime(r core.ConnectionRecord) time.Time {
	if !r.CredentialsUpdated.IsZero() {
		return r.CredentialsUpdated
	}
	return r.LastConnected
}
func connectionTime(r core.ConnectionRecord) time.Time {
	if r.CredentialsUpdated.After(r.LastConnected) {
		return r.CredentialsUpdated
	}
	return r.LastConnected
}

// Immutable private snapshots preserve changes without an ever-growing single file.
// Each agent owns its session files; the daemon alone writes manual overlays.
func (s *Store) archiveConnection(r core.ConnectionRecord, account bool) error {
	dir, err := s.connectionDir(r.Instance, false)
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "versions")
	if err = os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("invalid connection versions directory")
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	h := sha256.Sum256(b)
	name := r.Session + "." + hex.EncodeToString(h[:]) + ".json"
	var delta int64
	if account {
		delta = int64(len(b))
		if existing, e := os.Stat(filepath.Join(dir, name)); e == nil {
			delta -= existing.Size()
		}
		if s.maxBytes > 0 && s.used+delta > s.maxBytes {
			return errors.New("connection storage capacity reached")
		}
	}
	if err = privateConnectionWrite(dir, name, r); err != nil {
		return err
	}
	if account {
		s.used += delta
	}
	return nil
}

// A folder entry retains only the file location and opaque group key. The
// snapshot may also cache redacted group summaries, never password values.
type connectionRef struct{ instance, session, version string }

func (ref connectionRef) read(s *Store) (core.ConnectionRecord, error) {
	if ref.version == "" {
		return s.Connection(ref.instance, ref.session, true)
	}
	var r core.ConnectionRecord
	err := privateConnectionRead(filepath.Join(s.root, ref.instance, "connections", "versions", ref.version), &r)
	if err == nil && (r.Version != 1 || r.Instance != ref.instance || !connectionSession.MatchString(r.Session)) {
		err = errors.New("invalid historical connection")
	}
	return r, err
}

type indexedFolder struct {
	complete bool
	info     os.FileInfo
	entries  map[connectionRef]string
}
type connectionIndex struct {
	metadata *sync.Map // group key to redacted ConnectionGroup, valid for this snapshot
	folders  map[string]*indexedFolder
	groups   map[string][]connectionRef
	keys     []string
}

// Files are published by rename. A directory change invalidates its current
// records (including manual overlays); version filenames are content-addressed.
func (s *Store) refreshConnectionIndex(ctx context.Context, needWarnings bool) (connectionIndex, []string, error) {
	select {
	case s.indexGate <- struct{}{}:
		defer func() { <-s.indexGate }()
	case <-ctx.Done():
		return connectionIndex{}, nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return connectionIndex{}, nil, err
	}
	dirs, err := os.ReadDir(s.root)
	if err != nil {
		return connectionIndex{}, nil, err
	}
	folders := make(map[string]*indexedFolder)
	var warnings []string
	warn := func() {
		if len(warnings) == 0 {
			warnings = append(warnings, "Some private connection records could not be read; connection history may be incomplete.")
		}
	}
	if s.indexScans == nil {
		s.indexScans = make(map[string]*indexedFolder)
	}
	changed := false
	for _, d := range dirs {
		if !d.IsDir() || !validID.MatchString(d.Name()) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return connectionIndex{}, nil, err
		}
		if needWarnings && len(warnings) == 0 {
			var state State
			if d.Name() == s.instance {
				state = s.Status()
			} else {
				_ = privateConnectionRead(filepath.Join(s.root, d.Name(), "state.json"), &state)
			}
			if state.ConnectionError != "" {
				warn()
			}
		}
		dir, rootInfo, err := s.connectionDirInfo(d.Name())
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			warn()
			continue
		}
		type dirEntry struct {
			path string
			info os.FileInfo
		}
		paths := []dirEntry{{path: dir, info: rootInfo}}
		versionsPath := filepath.Join(dir, "versions")
		if vinfo, verr := os.Lstat(versionsPath); verr == nil {
			if !vinfo.IsDir() || vinfo.Mode()&os.ModeSymlink != 0 {
				warn()
			} else {
				paths = append(paths, dirEntry{path: versionsPath, info: vinfo})
			}
		} else if !errors.Is(verr, os.ErrNotExist) {
			warn()
		}
		for _, item := range paths {
			path, info := item.path, item.info
			old := s.indexScans[path]
			same := old != nil && old.info.ModTime().Equal(info.ModTime()) && os.SameFile(old.info, info)
			folder := old
			if !same {
				folder = &indexedFolder{info: info, entries: make(map[connectionRef]string)}
				s.indexScans[path] = folder
			}
			folders[path] = folder
			if s.connectionIndex.folders[path] != folder || !folder.complete {
				changed = true
			}
			if folder.complete {
				continue
			}
			if err := s.scanConnectionFolder(ctx, d.Name(), path, path != dir, folder, old); err != nil {
				if ctx.Err() != nil {
					return connectionIndex{}, nil, ctx.Err()
				}
				warn()
			}
		}
	}
	s.indexScans = folders
	if s.connectionIndex.metadata == nil || changed || len(folders) != len(s.connectionIndex.folders) {
		idx := connectionIndex{metadata: new(sync.Map), folders: make(map[string]*indexedFolder, len(folders)), groups: make(map[string][]connectionRef)}
		for path, folder := range folders {
			// An incomplete scan may resume in place. Only a fully indexed folder
			// can identify the same published contents on the next request.
			if folder.complete {
				idx.folders[path] = folder
			} else {
				idx.folders[path] = nil
			}
			if err := ctx.Err(); err != nil {
				return connectionIndex{}, nil, err
			}
			for ref, key := range folder.entries {
				idx.groups[key] = append(idx.groups[key], ref)
			}
		}
		for _, refs := range idx.groups {
			sort.Slice(refs, func(i, j int) bool {
				a, b := refs[i], refs[j]
				if a.instance != b.instance {
					return a.instance < b.instance
				}
				if a.session != b.session {
					return a.session < b.session
				}
				return a.version < b.version
			})
		}
		idx.keys = slices.Sorted(maps.Keys(idx.groups))
		s.connectionIndex = idx
	}
	return s.connectionIndex, warnings, nil
}

// Keep progress across cancelled requests. Versions are immutable across renames;
// current records and manual overlays are valid only at the folder's observed stamp.
func (s *Store) scanConnectionFolder(ctx context.Context, instance, path string, versions bool, folder, old *indexedFolder) error {
	files, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	var readErr error
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		stem, ok := strings.CutSuffix(file.Name(), ".json")
		if !ok {
			continue
		}
		ref := connectionRef{instance: instance}
		if versions {
			ref.version = file.Name()
			if old != nil && old.entries[ref] != "" {
				folder.entries[ref] = old.entries[ref]
				continue
			}
		} else {
			if !connectionSession.MatchString(stem) {
				continue
			}
			ref.session = stem
		}
		if folder.entries[ref] != "" {
			continue
		}
		r, err := ref.read(s)
		if err != nil {
			readErr = err
			continue
		}
		folder.entries[ref] = ConnectionKey(r)
	}
	folder.complete = readErr == nil
	return readErr
}

func (s *Store) indexedGroup(ctx context.Context, key string, refs []connectionRef) (ConnectionGroup, error) {
	var current core.ConnectionRecord
	type groupRecord struct {
		core.ConnectionRecord
		current bool
	}
	records := make([]groupRecord, 0, len(refs))
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return ConnectionGroup{}, err
		}
		r, err := ref.read(s)
		if err != nil {
			return ConnectionGroup{}, err
		}
		if ConnectionKey(r) != key {
			return ConnectionGroup{}, errors.New("connection changed during lookup; refresh the connection list")
		}
		if ref.version == "" && (current.Session == "" || connectionTime(r).After(connectionTime(current)) || (connectionTime(r).Equal(connectionTime(current)) && r.Instance+"/"+r.Session < current.Instance+"/"+current.Session)) {
			current = r
		}
		records = append(records, groupRecord{r, ref.version == ""})
	}
	if len(records) == 0 {
		return ConnectionGroup{}, errors.New("connection information was not recorded")
	}
	sort.SliceStable(records, func(i, j int) bool {
		a, b := connectionTime(records[i].ConnectionRecord), connectionTime(records[j].ConnectionRecord)
		if !a.Equal(b) {
			return a.Before(b)
		}
		return records[i].Instance+"/"+records[i].Session < records[j].Instance+"/"+records[j].Session
	})
	latest := records[len(records)-1]
	g := ConnectionGroup{currentName: latest.current, ConnectionRecord: latest.ConnectionRecord, Key: key, CanEdit: latest.Protocol == "telnet" && current.Session != "", EditInstance: current.Instance, EditSession: current.Session, JumpPasswordChanges: make([][]PasswordChange, len(latest.SSHJumps))}
	appendChange := func(history []PasswordChange, password string, at time.Time) []PasswordChange {
		if len(history) == 0 && password == "" {
			return history
		}
		if len(history) == 0 || history[len(history)-1].Password != password {
			return append(history, PasswordChange{password, at})
		}
		return history
	}
	jumpHosts := make([]string, len(latest.SSHJumps))
	for i, jump := range latest.SSHJumps {
		jumpHosts[i] = strings.ToLower(jump.Host)
	}
	for _, r := range records {
		if err := ctx.Err(); err != nil {
			return ConnectionGroup{}, err
		}
		if r.FirstConnected.Before(g.FirstConnected) {
			g.FirstConnected = r.FirstConnected
		}
		if r.LastConnected.After(g.LastConnected) {
			g.LastConnected = r.LastConnected
		}
		g.PasswordChanges = appendChange(g.PasswordChanges, r.Target.Password, credentialTime(r.ConnectionRecord))
		for i, jump := range latest.SSHJumps {
			for _, old := range r.SSHJumps {
				if old.Port == jump.Port && old.Username == jump.Username && strings.ToLower(old.Host) == jumpHosts[i] {
					g.JumpPasswordChanges[i] = appendChange(g.JumpPasswordChanges[i], old.Password, credentialTime(r.ConnectionRecord))
					break
				}
			}
		}
	}
	if len(g.PasswordChanges) > 0 {
		g.PasswordHistoryCount = len(g.PasswordChanges) - 1
	}
	return g, nil
}
func redactGroup(g *ConnectionGroup) {
	g.Target.HasPassword = g.Target.Password != ""
	g.Target.Password = ""
	// Copy before clearing: the selected record and its private values remain independent.
	g.SSHJumps = append([]core.ConnectionEndpoint(nil), g.SSHJumps...)
	for i := range g.SSHJumps {
		g.SSHJumps[i].HasPassword = g.SSHJumps[i].Password != ""
		g.SSHJumps[i].Password = ""
	}
	g.PasswordChanges = nil
	g.JumpPasswordChanges = nil
}

// Repeated list/detail requests reuse redacted summaries; the secrets POST always reads disk.
func (s *Store) groupMetadata(ctx context.Context, idx connectionIndex, key string) (ConnectionGroup, error) {
	if err := ctx.Err(); err != nil {
		return ConnectionGroup{}, err
	}
	if value, ok := idx.metadata.Load(key); ok {
		g := value.(ConnectionGroup)
		g.SSHJumps = slices.Clone(g.SSHJumps)
		if g.currentName {
			s.loadConnectionName(&g.ConnectionRecord)
		}
		return g, nil
	}
	g, err := s.indexedGroup(ctx, key, idx.groups[key])
	if err != nil {
		return ConnectionGroup{}, err
	}
	redactGroup(&g)
	idx.metadata.Store(key, g)
	g.SSHJumps = slices.Clone(g.SSHJumps)
	return g, nil
}
func (s *Store) GroupedConnections(ctx context.Context, after string, limit int) (ConnectionGroupPage, error) {
	page := ConnectionGroupPage{Items: []ConnectionGroup{}}
	if limit < 1 || limit > 100 {
		return page, errors.New("limit must be 1..100")
	}
	if after != "" {
		b, e := hex.DecodeString(after)
		if e != nil || len(b) != 32 {
			return page, errors.New("invalid connection cursor")
		}
	}
	idx, warnings, err := s.refreshConnectionIndex(ctx, true)
	if err != nil {
		return page, err
	}
	page.Warnings = warnings
	start := sort.Search(len(idx.keys), func(i int) bool { return idx.keys[i] > after })
	for _, key := range idx.keys[start:] {
		if len(page.Items) == limit {
			page.NextCursor = page.Items[len(page.Items)-1].Key
			break
		}
		g, err := s.groupMetadata(ctx, idx, key)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, g)
	}
	return page, nil
}
func (s *Store) ConnectionGroup(ctx context.Context, key string, secrets bool) (ConnectionGroup, error) {
	b, e := hex.DecodeString(key)
	if e != nil || len(b) != 32 {
		return ConnectionGroup{}, errors.New("invalid connection key")
	}
	idx, _, err := s.refreshConnectionIndex(ctx, false)
	if err != nil {
		return ConnectionGroup{}, err
	}
	if !secrets {
		return s.groupMetadata(ctx, idx, key)
	}
	return s.indexedGroup(ctx, key, idx.groups[key])
}
