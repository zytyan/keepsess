package cli

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/zytyan/keepsess/internal/core"
	"github.com/zytyan/keepsess/internal/daemon"
	"github.com/zytyan/keepsess/internal/history"
	"github.com/zytyan/keepsess/internal/mcp"
	"github.com/zytyan/keepsess/internal/settings"
	"github.com/zytyan/keepsess/internal/web"
)

// The stdio service outlives the currently registered instance. A restore
// replaces the journal, daemon registration and local attach token together.
type serviceOwner struct {
	ctx      context.Context
	cfg      settings.Config
	server   *mcp.Server
	errout   io.Writer
	runtime  daemon.Runtime
	webError string

	mu     sync.Mutex
	closed bool
	store  *history.Store
	client *daemon.Client
	attach *mcp.AttachListener
}

func (o *serviceOwner) start() {
	if o.cfg.Web.Enabled {
		r, err := daemon.Ensure(o.ctx, o.cfg, launchDaemon)
		if err != nil {
			o.webError = err.Error()
		} else {
			if r.ConfigHash != o.cfg.Fingerprint() {
				fmt.Fprintln(o.errout, "keepsess: daemon uses previous Web/history settings; run keepsess daemon stop to reload ~/.keepsess.toml")
			}
			o.runtime = r
			o.cfg.History.Dir, o.cfg.History.MaxBytes = r.HistoryDir, r.HistoryMaxBytes
		}
	}
	m := o.server.Manager
	store, err := history.Open(o.cfg.History.Dir, m.InstanceID(), o.cfg.History.MaxBytes)
	if err != nil {
		fmt.Fprintln(o.errout, "keepsess connection storage unavailable:", err)
	}
	o.bind(m, store, false)
}

func (o *serviceOwner) bind(m *core.Manager, store *history.Store, restored bool) {
	o.store = store
	info := web.Info{InstanceID: m.InstanceID(), Error: o.webError}
	observe := o.cfg.Web.Enabled && o.webError == "" && store != nil
	if observe {
		m.SetEventSink(store)
	} else if store != nil {
		// Keep private reconnect metadata even when terminal history is disabled.
		m.SetConnectionSink(store)
	} else if o.cfg.Web.Enabled {
		info.Error = "instance storage unavailable"
	}
	if restored {
		m.StartRestored()
	}
	webInfo := func() any { return info }
	if observe {
		client := daemon.Connect(o.ctx, o.cfg, m, store, o.runtime, launchDaemon)
		o.client = client
		webInfo = func() any { return client.Info() }
		fmt.Fprintln(o.errout, "keepsess Web:", o.runtime.Info.URL, "(shared daemon; input archived; default read-only)")
	} else if info.Error != "" {
		fmt.Fprintln(o.errout, "keepsess Web unavailable:", info.Error)
	}
	o.server.SetInstance(m, webInfo)
	if o.cfg.Attach.Enabled {
		al, err := o.server.StartAttach(o.ctx, o.cfg.RuntimeDir())
		if err != nil {
			fmt.Fprintln(o.errout, "keepsess local attach unavailable:", err)
		} else {
			o.attach = al
		}
	}
}

func (o *serviceOwner) restore(ctx context.Context, id string) error {
	store, m, err := history.Resume(ctx, o.cfg.History.Dir, id, o.cfg.History.MaxBytes)
	if err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed || ctx.Err() != nil {
		store.Close()
		return context.Canceled
	}
	o.release()
	o.bind(m, store, true)
	return nil
}

func (o *serviceOwner) release() {
	if o.attach != nil {
		o.attach.Close()
		o.attach = nil
	}
	if o.client != nil {
		o.client.Close()
		o.client = nil
	}
	if o.store != nil {
		o.store.Close()
		state := o.store.Status()
		if state.Error != "" {
			fmt.Fprintln(o.errout, "keepsess history:", state.Error)
		}
		if state.ConnectionError != "" {
			fmt.Fprintln(o.errout, "keepsess connection storage:", state.ConnectionError)
		}
		o.store = nil
	}
}

func (o *serviceOwner) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.closed = true
	o.server.Manager.Shutdown()
	o.release()
}
