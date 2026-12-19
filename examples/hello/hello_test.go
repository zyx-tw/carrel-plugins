package main

import (
	"context"
	"strings"
	"testing"

	"github.com/zyx-tw/carrel-plugins/sdk/pluginpb"
	"github.com/zyx-tw/carrel-plugins/sdk/plugintest"
)

func create(key string) *pluginpb.StartRequest {
	return &pluginpb.StartRequest{IdempotencyKey: key, Operation: "create", Params: `{"name":"web"}`,
		Reservation: "hello/host/t1/web", Calls: true}
}

// The rules of the protocol that a test sees from outside.
func TestTheProtocol(t *testing.T) {
	dir := t.TempDir()
	fresh := func() pluginpb.PluginServer { return newServer(dir) }
	plugintest.Describe(t, fresh())
	plugintest.UnknownKey(t, fresh())
	plugintest.SameKey(t, fresh(), create("k1"))
	plugintest.Restart(t, fresh, create("k2"))
}

// A create asks for a VM, then for the greeting in it, and answers with the
// report the step left.
func TestACreateAsksForAMachineThenAStep(t *testing.T) {
	s := newServer(t.TempDir())
	ctx := context.Background()
	op, err := s.StartOperation(ctx, create("k1"))
	if err != nil || op.Done || len(op.Requests) != 1 || op.Requests[0].Kind != "machine_create" || !strings.Contains(op.Requests[0].Args, `"hello-web"`) {
		t.Fatalf("start: %v %v", op, err)
	}
	get := func(answers ...*pluginpb.Answer) *pluginpb.Operation {
		op, err := s.GetOperation(ctx, &pluginpb.GetRequest{IdempotencyKey: "k1", Answers: answers})
		if err != nil {
			t.Fatal(err)
		}
		return op
	}
	vm := &pluginpb.Answer{Id: "vm", State: "succeeded", Result: `{"machine":{"vmid":"10123","name":"hello-web"}}`}
	op = get(vm)
	if op.Done || len(op.Requests) != 2 || op.Requests[1].Kind != "guest" || !strings.Contains(op.Requests[1].Args, `"10123"`) {
		t.Fatalf("after the VM: %v", op)
	}
	greet := &pluginpb.Answer{Id: "greet", State: "succeeded", Result: `{"exit_code":0,"output":"","report":{"greeting":"hello, web","hostname":"hello-web"}}`}
	op = get(vm, greet)
	if !op.Done || op.State != "succeeded" || !strings.Contains(op.Result, `"greeting":"hello, web"`) {
		t.Fatalf("after the greeting: %v", op)
	}
	// Done is kept: a get with no answers gets the same outcome.
	if again := get(); again.Result != op.Result {
		t.Fatalf("again: %v", again)
	}
}

// A VM that could not be made leaves nothing, and Carrel drops the record.
func TestAFailedMachineMadeNothing(t *testing.T) {
	s := newServer(t.TempDir())
	ctx := context.Background()
	if _, err := s.StartOperation(ctx, create("k1")); err != nil {
		t.Fatal(err)
	}
	op, _ := s.GetOperation(ctx, &pluginpb.GetRequest{IdempotencyKey: "k1",
		Answers: []*pluginpb.Answer{{Id: "vm", State: "failed", Error: "over quota", ErrorCode: "quota_exceeded"}}})
	if !op.Done || op.ErrorCode != "quota_exceeded" || op.ErrorDetails != `{"made_nothing":true}` {
		t.Fatalf("failed: %v", op)
	}
}

// An agent that cannot answer requests gets a refusal, not a run that
// waits forever.
func TestACreateNeedsAnAgentThatAnswers(t *testing.T) {
	r := create("k1")
	r.Calls = false
	if _, err := newServer(t.TempDir()).StartOperation(context.Background(), r); !plugintest.ErrRefused(err) {
		t.Fatalf("start without calls: %v", err)
	}
}
