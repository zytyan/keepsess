package core

import (
	"crypto/rand"
	"errors"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var processInstanceID = func() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("cannot generate process instance ID")
	}
	return encodeInstanceID(b[:])
}()

// Bitcoin Base58 preserves the random bytes, including leading zero bytes.
func encodeInstanceID(raw []byte) string {
	const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	n := new(big.Int).SetBytes(raw)
	base, remainder := big.NewInt(58), new(big.Int)
	encoded := make([]byte, 0, len(raw)*2)
	for n.Sign() > 0 {
		n.QuoRem(n, base, remainder)
		encoded = append(encoded, alphabet[remainder.Int64()])
	}
	for _, b := range raw {
		if b != 0 {
			break
		}
		encoded = append(encoded, alphabet[0])
	}
	for i, j := 0, len(encoded)-1; i < j; i, j = i+1, j-1 {
		encoded[i], encoded[j] = encoded[j], encoded[i]
	}
	return string(encoded)
}

func newInstanceID() string           { return processInstanceID }
func (m *Manager) InstanceID() string { return m.instanceID }

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
var reservedName = regexp.MustCompile(`^(s|task)[0-9]+$`)

func validateName(name string) error {
	if name != "" && (!namePattern.MatchString(name) || reservedName.MatchString(name)) {
		return errors.New("name must be 1..64 ASCII letters/digits/._-, start with a letter/digit, and not use reserved sN/taskN IDs; nothing sent")
	}
	return nil
}

// Manager.mu is held. Expired aliases are removed before name reuse.
func (m *Manager) resolveSessionLocked(ref string) string {
	for name, id := range m.sessionNames {
		if s := m.sessions[id]; s != nil {
			s.mu.Lock()
			disposed := s.disposed
			s.mu.Unlock()
			if disposed {
				delete(m.sessionNames, name)
			}
		} else if m.pending[id] == nil {
			delete(m.sessionNames, name)
		}
	}
	if id := m.sessionNames[ref]; id != "" {
		return id
	}
	return ref
}

func (m *Manager) RenameSession(ref, name string) (Result, error) {
	if name == "" {
		return Result{}, errors.New("name is required")
	}
	if err := validateName(name); err != nil {
		return Result{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.resolveSessionLocked(ref)
	s := m.sessions[id]
	if s == nil {
		return Result{}, m.sessionErrorLocked(ref)
	}
	defer m.checkpointLocked()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.disposed {
		return Result{}, m.sessionErrorLocked(ref)
	}
	if s.reconnecting {
		return Result{}, errors.New("busy: reconnect in progress")
	}
	if other := m.sessionNames[name]; other != "" && other != id {
		return Result{}, errors.New("duplicate session name")
	}
	delete(m.sessionNames, s.name)
	s.name = name
	s.recordLocked("session", nil, "", "", nil)
	m.sessionNames[name] = id
	s.lastUse = time.Now()
	return s.statusLocked(), nil
}

func (m *Manager) RenameTask(ref, name string) (Result, error) {
	if name == "" {
		return Result{}, errors.New("name is required")
	}
	if err := validateName(name); err != nil {
		return Result{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var selected *Task
	for _, s := range m.sessions {
		s.mu.Lock()
		s.pruneTasksLocked(time.Now())
		for _, t := range s.tasks {
			if t.out.webShell {
				continue
			}
			t.out.mu.Lock()
			matches := t.out.handle == ref || t.out.name == ref
			duplicate := t.out.name == name && !matches
			t.out.mu.Unlock()
			if duplicate {
				s.mu.Unlock()
				return Result{}, errors.New("duplicate task name")
			}
			if matches && !s.disposed && !s.reconnecting {
				selected = t
			}
		}
		s.mu.Unlock()
	}
	if selected == nil {
		return Result{}, &TaskLookupError{Handle: ref, InstanceID: m.instanceID}
	}
	s := selected.session
	s.mu.Lock()
	defer s.mu.Unlock()
	selected.out.mu.Lock()
	defer selected.out.mu.Unlock()
	if s.tasks[selected.out.handle] != selected || s.disposed || s.reconnecting || selected.out.disposed {
		return Result{}, errors.New("unknown or expired task; inspect task_list")
	}
	selected.out.name = name
	selected.out.recordLocked("task", nil, "", "", nil)
	s.lastUse = time.Now()
	return selected.out.statusLocked(), nil
}

// Instance names are descriptive labels, not aliases or protocol handles.
// Different instances may share a label; the random stable ID disambiguates.
func (m *Manager) InstanceName() string { m.mu.Lock(); defer m.mu.Unlock(); return m.instanceName }
func (m *Manager) RenameInstance(name string) (Result, error) {
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 64 || strings.TrimSpace(name) != name || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return Result{}, errors.New("instance_name must be 1..64 printable Unicode characters without surrounding whitespace")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.instanceName = name
	m.checkpointLocked()
	if m.events != nil {
		m.events.Emit(Event{Kind: "instance", Name: name, Time: time.Now().UTC()})
	}
	return Result{InstanceID: m.instanceID, InstanceName: name}, nil
}
