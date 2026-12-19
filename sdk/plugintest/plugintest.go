// Package plugintest checks a plugin against the plugin protocol from its own
// Go tests, with no node, no Carrel and no Proxmox VE.
//
// Each helper takes the plugin's server, the value it registers with
// pluginpb.RegisterPluginServer, and fails the test with the rule it breaks:
//
//	func TestContract(t *testing.T) {
//		plugintest.Describe(t, myplugin.NewServer())
//		plugintest.UnknownKey(t, myplugin.NewServer())
//	}
//
// spec/README.md has the rules. These helpers cover the ones a test can see
// from outside; a plugin still needs tests of its own work, against a fake of
// the system it drives.
package plugintest

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/zyx-tw/carrel-plugins/sdk/contract"
	"github.com/zyx-tw/carrel-plugins/sdk/pluginpb"
)

// Describe asks srv to describe itself and fails t for every rule of the
// contract the answer breaks. It returns the answer.
func Describe(t testing.TB, srv pluginpb.PluginServer) *pluginpb.DescribeResponse {
	t.Helper()
	d, err := srv.Describe(context.Background(), &pluginpb.DescribeRequest{})
	if err != nil {
		t.Fatalf("Describe: %v", err)
	}
	for _, e := range contract.Check(d) {
		t.Errorf("Describe: %v", e)
	}
	return d
}

// UnknownKey fails t unless GetOperation answers NOT_FOUND for a key the
// plugin never had. Carrel takes NOT_FOUND as proof that nothing ran.
func UnknownKey(t testing.TB, srv pluginpb.PluginServer) {
	t.Helper()
	_, err := srv.GetOperation(context.Background(), &pluginpb.GetRequest{IdempotencyKey: "plugintest-never-started"})
	if status.Code(err) != codes.NotFound {
		t.Errorf("GetOperation of an unknown key: got %v, want NOT_FOUND", err)
	}
}

// SameKey starts req twice and fails t unless the second start answers with
// the operation of the first, and GetOperation of the key finds it. It
// returns the first answer. A plugin that refuses the first start fails it
// too: give a request the plugin accepts.
func SameKey(t testing.TB, srv pluginpb.PluginServer, req *pluginpb.StartRequest) *pluginpb.Operation {
	t.Helper()
	ctx := context.Background()
	first, err := srv.StartOperation(ctx, req)
	if err != nil {
		t.Fatalf("StartOperation: %v", err)
	}
	again, err := srv.StartOperation(ctx, req)
	if err != nil {
		t.Fatalf("StartOperation again with the same key: %v", err)
	}
	if again.GetIdempotencyKey() != req.GetIdempotencyKey() || again.GetTask() != first.GetTask() {
		t.Errorf("StartOperation again with the same key started another run: %v, then %v", first, again)
	}
	got, err := srv.GetOperation(ctx, &pluginpb.GetRequest{IdempotencyKey: req.GetIdempotencyKey()})
	if err != nil {
		t.Fatalf("GetOperation of a started key: %v", err)
	}
	if got.GetIdempotencyKey() != req.GetIdempotencyKey() {
		t.Errorf("GetOperation answered key %q, want %q", got.GetIdempotencyKey(), req.GetIdempotencyKey())
	}
	if (req.GetDryRun()) && !first.GetDone() {
		t.Errorf("a dry run must be done in its first answer: %v", first)
	}
	return first
}

// OtherOperation fails t unless a start of a known key for another operation
// is refused. Carrel never sends one, so a plugin that accepts it would mix
// two runs up after a lost answer.
func OtherOperation(t testing.TB, srv pluginpb.PluginServer, req *pluginpb.StartRequest, other string) {
	t.Helper()
	ctx := context.Background()
	if _, err := srv.StartOperation(ctx, req); err != nil {
		t.Fatalf("StartOperation: %v", err)
	}
	mixed := proto.Clone(req).(*pluginpb.StartRequest)
	mixed.Operation = other
	if op, err := srv.StartOperation(ctx, mixed); err == nil && op.GetState() != "failed" {
		t.Errorf("a start of key %q for operation %s was accepted: %v", req.GetIdempotencyKey(), other, op)
	}
}

// Restart starts req on one server, makes a second one with fresh (as a
// restarted plugin would be, on the same state directory) and fails t unless
// the second finds the operation by its key.
func Restart(t testing.TB, fresh func() pluginpb.PluginServer, req *pluginpb.StartRequest) {
	t.Helper()
	ctx := context.Background()
	if _, err := fresh().StartOperation(ctx, req); err != nil {
		t.Fatalf("StartOperation: %v", err)
	}
	got, err := fresh().GetOperation(ctx, &pluginpb.GetRequest{IdempotencyKey: req.GetIdempotencyKey()})
	if err != nil {
		t.Fatalf("GetOperation after a restart: %v (a plugin keeps every run it started in $STATE_DIRECTORY)", err)
	}
	if got.GetIdempotencyKey() != req.GetIdempotencyKey() {
		t.Errorf("GetOperation after a restart answered key %q, want %q", got.GetIdempotencyKey(), req.GetIdempotencyKey())
	}
}

// ErrRefused tells whether err is a refusal Carrel shows to the member as is:
// INVALID_ARGUMENT or FAILED_PRECONDITION.
func ErrRefused(err error) bool {
	var s interface{ GRPCStatus() *status.Status }
	if !errors.As(err, &s) {
		return false
	}
	c := s.GRPCStatus().Code()
	return c == codes.InvalidArgument || c == codes.FailedPrecondition
}
