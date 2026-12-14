package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zytyan/keepsess/internal/core"
)

func TestRestoreExcludesConcurrentCallsAndInvalidReferences(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	s := &Server{Manager: core.NewManager(), Restore: func(context.Context, string) error {
		close(entered)
		<-release
		return errors.New("fixture invalid archive")
	}}
	id := s.Manager.InstanceID()
	for _, args := range []map[string]any{{}, {"instance_id": ""}, {"instance_id": "old", "reconnect": true}} {
		if v := directCall(t, s, "restore", args); v["error"] == nil || v["instance_id"] != id {
			t.Fatal(v)
		}
	}
	done := make(chan any, 1)
	go func() {
		done <- s.call(context.Background(), json.RawMessage(`{"name":"restore","arguments":{"instance_id":"old"}}`))
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("restore did not start")
	}
	for _, tool := range []string{"connect", "restore", "close_all", "list"} {
		v := directCall(t, s, tool, map[string]any{})
		if v["instance_id"] != id || !strings.Contains(v["error"].(string), "busy") {
			t.Fatal(v)
		}
	}
	close(release)
	result := (<-done).(map[string]any)
	if result["isError"] != true || result["structuredContent"].(map[string]any)["instance_id"] != id {
		t.Fatal(result)
	}
	if v := directCall(t, s, "list", map[string]any{}); v["instance_id"] != id || v["error"] != nil {
		t.Fatal(v)
	}
}

func TestToolResultIdentifiesInstanceIncludingEmptyArrayAndFallbackError(t *testing.T) {
	s := &Server{Manager: core.NewManager()}
	id := s.Manager.InstanceID()
	if v := s.toolResult([]any{}, nil).(map[string]any); v["_meta"].(map[string]any)["instance_id"] != id {
		t.Fatal(v)
	}
	for _, value := range []any{map[string]any{"complete": true}, core.ConfigResult{}, core.Result{}, nil} {
		var err error
		if value == nil {
			err = context.DeadlineExceeded
		}
		out := s.toolResult(value, err).(map[string]any)
		text := out["content"].([]any)[0].(map[string]any)["text"]
		b, _ := json.Marshal(out["structuredContent"])
		if text != string(b) || !strings.Contains(string(b), `"instance_id":"`+id+`"`) {
			t.Fatal(out)
		}
	}
}
