package mcp

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	AttachProtocol   = 1
	MaxAttachClients = 8
	attachAuthLimit  = 3 * time.Second
	attachAuthBytes  = 1024
)

// AttachDescriptor is written to <runtimeDir>/instances/<instance_id>.json with 0600 permissions.
// Tokens never enter MCP tool results or initialize._meta.
type AttachDescriptor struct {
	Protocol   int    `json:"protocol"`
	InstanceID string `json:"instance_id"`
	PID        int    `json:"pid"`
	Address    string `json:"address"`
	Token      string `json:"token"`
}

// AttachListener accepts authenticated local MCP JSON-RPC connections directly
// on a running keepsess serve process without going through the Web daemon.
type AttachListener struct {
	server   *Server
	listener net.Listener
	path     string
	token    string
	id       string
	ctx      context.Context
	cancel   context.CancelFunc
	slots    chan struct{}
	mu       sync.Mutex
	conns    map[net.Conn]struct{}
	wg       sync.WaitGroup
	once     sync.Once
}

func AttachPath(runtimeDir, instanceID string) string {
	return filepath.Join(runtimeDir, "instances", instanceID+".json")
}

func (s *Server) StartAttach(parent context.Context, runtimeDir string) (*AttachListener, error) {
	if s == nil || s.Manager == nil {
		return nil, errors.New("mcp server manager is required")
	}
	if runtimeDir == "" {
		return nil, errors.New("runtime directory is required")
	}
	instanceID := s.Manager.InstanceID()
	if instanceID == "" {
		return nil, errors.New("instance id is required")
	}
	dir := filepath.Join(runtimeDir, "instances")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokenBytes)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	desc := AttachDescriptor{
		Protocol:   AttachProtocol,
		InstanceID: instanceID,
		PID:        os.Getpid(),
		Address:    ln.Addr().String(),
		Token:      token,
	}
	path := AttachPath(runtimeDir, instanceID)
	if err := writePrivateJSON(path, desc); err != nil {
		_ = ln.Close()
		return nil, err
	}

	ctx, cancel := context.WithCancel(parent)
	al := &AttachListener{
		server:   s,
		listener: ln,
		path:     path,
		token:    token,
		id:       instanceID,
		ctx:      ctx,
		cancel:   cancel,
		slots:    make(chan struct{}, MaxAttachClients),
		conns:    make(map[net.Conn]struct{}),
	}
	al.wg.Add(1)
	go al.acceptLoop()
	return al, nil
}

func writePrivateJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".attach-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (a *AttachListener) Address() string { return a.listener.Addr().String() }
func (a *AttachListener) Path() string    { return a.path }

func (a *AttachListener) Close() error {
	var err error
	a.once.Do(func() {
		a.cancel()
		err = a.listener.Close()
		_ = os.Remove(a.path)
		a.mu.Lock()
		for c := range a.conns {
			_ = c.Close()
		}
		a.mu.Unlock()
		a.wg.Wait()
	})
	return err
}

func (a *AttachListener) acceptLoop() {
	defer a.wg.Done()
	for {
		conn, err := a.listener.Accept()
		if err != nil {
			if a.ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		select {
		case a.slots <- struct{}{}:
		default:
			_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
			_, _ = io.WriteString(conn, `{"ok":false,"error":"too many attached clients"}`+"\n")
			_ = conn.Close()
			continue
		}
		a.mu.Lock()
		if a.ctx.Err() != nil {
			a.mu.Unlock()
			<-a.slots
			_ = conn.Close()
			return
		}
		a.conns[conn] = struct{}{}
		a.mu.Unlock()

		a.wg.Add(1)
		go a.handle(conn)
	}
}

func (a *AttachListener) handle(conn net.Conn) {
	defer a.wg.Done()
	defer func() { <-a.slots }()
	defer func() {
		a.mu.Lock()
		delete(a.conns, conn)
		a.mu.Unlock()
		_ = conn.Close()
	}()

	_ = conn.SetDeadline(time.Now().Add(attachAuthLimit))
	reader := bufio.NewReaderSize(conn, 64*1024)
	line, err := readBoundedLine(reader, attachAuthBytes)
	if err != nil {
		return
	}
	var req struct {
		Auth string `json:"auth"`
	}
	if err := json.Unmarshal(line, &req); err != nil || len(req.Auth) != len(a.token) ||
		subtle.ConstantTimeCompare([]byte(req.Auth), []byte(a.token)) != 1 {
		_, _ = io.WriteString(conn, `{"ok":false,"error":"unauthorized"}`+"\n")
		return
	}
	ack, _ := json.Marshal(map[string]any{"ok": true, "instance_id": a.id})
	if _, err := conn.Write(append(ack, '\n')); err != nil {
		return
	}
	_ = conn.SetDeadline(time.Time{})

	connCtx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	_ = a.server.serve(context.WithValue(connCtx, attachedClient{}, true), reader, conn, false)
}

func readBoundedLine(r *bufio.Reader, limit int) ([]byte, error) {
	var out []byte
	for {
		frag, more, err := r.ReadLine()
		if err != nil {
			return nil, err
		}
		if len(out)+len(frag) > limit {
			return nil, fmt.Errorf("auth line exceeds %d bytes", limit)
		}
		out = append(out, frag...)
		if !more {
			return out, nil
		}
	}
}
