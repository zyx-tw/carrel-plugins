package main

import (
	"context"
	"testing"

	"github.com/zyx-tw/carrel-plugins/sdk/pluginpb"
	"github.com/zyx-tw/carrel-plugins/sdk/plugintest"
)

func set(key, text string) *pluginpb.StartRequest {
	return &pluginpb.StartRequest{IdempotencyKey: key, Operation: "set", Params: `{"machine":"web","text":"` + text + `"}`}
}

// The rules of the protocol that a test sees from outside.
func TestTheProtocol(t *testing.T) {
	dir := t.TempDir()
	fresh := func() pluginpb.PluginServer { return newServer(dir) }
	plugintest.Describe(t, fresh())
	plugintest.UnknownKey(t, fresh())
	plugintest.SameKey(t, fresh(), set("k1", "backups on Friday"))
	plugintest.Restart(t, fresh, set("k2", "after a restart"))
}

// The plugin's own work: a note comes back, and a bad request is refused.
func TestANoteComesBack(t *testing.T) {
	s := newServer(t.TempDir())
	ctx := context.Background()
	if _, err := s.StartOperation(ctx, set("k1", "hello")); err != nil {
		t.Fatal(err)
	}
	op, err := s.StartOperation(ctx, &pluginpb.StartRequest{IdempotencyKey: "k2", Operation: "get", Params: `{"machine":"web"}`})
	if err != nil || op.Result != `{"note":"hello"}` {
		t.Fatalf("get: %v %v", op, err)
	}
	_, err = s.StartOperation(ctx, &pluginpb.StartRequest{IdempotencyKey: "k3", Operation: "set", Params: `{"machine":"web"}`})
	if !plugintest.ErrRefused(err) {
		t.Fatalf("set without text: %v", err)
	}
}
