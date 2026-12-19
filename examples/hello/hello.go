// Command hello is the example of a plugin that owns machines (revision 5).
// A member asks for a host by name. The plugin asks Carrel for a VM, writes
// the name into it, runs one step that greets it, and answers with the
// step's report. Deleting the host lets Carrel delete the VM.
//
// The plugin never reaches the control plane or the guest itself: it asks in
// its answer, and reads how each request went on the next GetOperation. Its
// runs live in one file of $STATE_DIRECTORY.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/zyx-tw/carrel-plugins/sdk/contract"
	"github.com/zyx-tw/carrel-plugins/sdk/durable"
	"github.com/zyx-tw/carrel-plugins/sdk/pluginpb"
)

// version is set at build time: -ldflags "-X main.version=0.1.0".
var version = "0.1.0"

const (
	createSchema = `{"type":"object","properties":{"name":{"type":"string","pattern":"^[a-z][a-z0-9-]{0,19}$"},` +
		`"cpu":{"type":"integer","minimum":1,"maximum":4},"memory_mb":{"type":"integer","minimum":512,"maximum":8192},` +
		`"disk_gb":{"type":"integer","minimum":10,"maximum":40},"pause_seconds":{"type":"integer","minimum":0,"maximum":120}},` +
		`"required":["name"],"additionalProperties":false}`
	deleteSchema = `{"type":"object","properties":{"name":{"type":"string"}},"required":["name"],"additionalProperties":false}`
	listSchema   = `{"type":"object","properties":{},"additionalProperties":false}`
	// greet reads the request's input on its standard input and leaves its
	// report where Carrel reads it.
	greet = `import json, os, sys, time; i = json.load(sys.stdin); time.sleep(i.get("pause_seconds", 0)); ` +
		`n = open("/etc/hello/name").read().strip(); ` +
		`json.dump({"greeting": "hello, " + n, "input": i, "hostname": os.uname().nodename}, open(os.environ["CARREL_PLUGIN_REPORT"], "w"))`
)

// state is everything the plugin keeps: each run by its idempotency key.
type state struct {
	Runs map[string]*run `json:"runs"`
}

// run is one operation that changed something: what it asked for, and its
// answer once it is done.
type run struct {
	Operation string              `json:"operation"`
	Params    params              `json:"params"`
	VMID      string              `json:"vmid,omitempty"`
	Answer    *pluginpb.Operation `json:"answer,omitempty"`
}

type params struct {
	Name     string `json:"name"`
	CPU      int    `json:"cpu,omitempty"`
	MemoryMB int    `json:"memory_mb,omitempty"`
	DiskGB   int    `json:"disk_gb,omitempty"`
	// PauseSeconds makes the greeting wait first, as a long step does.
	PauseSeconds int `json:"pause_seconds,omitempty"`
}

type server struct {
	pluginpb.UnimplementedPluginServer
	dir string
	mu  sync.Mutex
}

func newServer(dir string) *server { return &server{dir: dir} }

func (s *server) Describe(context.Context, *pluginpb.DescribeRequest) (*pluginpb.DescribeResponse, error) {
	return &pluginpb.DescribeResponse{
		Name: "hello", Version: version, Contract: contract.Revision, SiteWide: true,
		Quota: []*pluginpb.QuotaDimension{{Name: "hello_hosts", DefaultLimit: 2, Title: "Hello hosts"}},
		Objects: []*pluginpb.ObjectKind{{
			Name: "host", Tenant: true, Machines: 1,
			Charges: []*pluginpb.Charge{{Dimension: "hello_hosts", Amount: 1}},
			Guest: &pluginpb.GuestChannel{
				Steps: []*pluginpb.GuestStep{{Name: "greet", Command: []string{"/usr/bin/python3", "-c", greet}}},
				Paths: []string{"/etc/hello"},
			},
		}},
		Operations: []*pluginpb.OperationType{
			{Name: "create", Description: "Make a hello host: a VM of yours that greets its name.", ParamsSchema: createSchema,
				Member: true, ObjectKind: "host", ObjectEffect: "create", ObjectParam: "name"},
			{Name: "delete", Description: "Delete a hello host and its VM.", ParamsSchema: deleteSchema,
				Member: true, Destructive: true, ObjectKind: "host", ObjectEffect: "delete", ObjectParam: "name"},
			{Name: "list", Description: "List your hello hosts.", ParamsSchema: listSchema,
				Member: true, ReadOnly: true, ObjectKind: "host", ObjectEffect: "list"},
		},
	}, nil
}

func (s *server) Probe(context.Context, *pluginpb.ProbeRequest) (*pluginpb.ProbeResponse, error) {
	if s.dir == "" {
		return &pluginpb.ProbeResponse{Reason: "STATE_DIRECTORY is not set"}, nil
	}
	return &pluginpb.ProbeResponse{Supported: true}, nil
}

func (s *server) StartOperation(_ context.Context, r *pluginpb.StartRequest) (*pluginpb.Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	// A key seen before gets its run, before any other check.
	if old, ok := st.Runs[r.IdempotencyKey]; ok {
		if old.Operation != r.Operation {
			return nil, status.Error(codes.FailedPrecondition, "this key was used for another operation")
		}
		op := s.answer(old, nil)
		op.IdempotencyKey = r.IdempotencyKey
		return op, nil
	}
	var p params
	if err := json.Unmarshal([]byte(r.Params), &p); err != nil {
		return nil, status.Error(codes.InvalidArgument, "params are not a JSON object")
	}
	done := &pluginpb.Operation{IdempotencyKey: r.IdempotencyKey, State: "succeeded", Done: true, Progress: 100, Result: "{}"}
	switch {
	case r.Operation == "list" || r.DryRun:
		// Carrel lists the records and plans a dry run: nothing to keep.
		return done, nil
	case r.Operation != "create" && r.Operation != "delete":
		return nil, status.Errorf(codes.InvalidArgument, "no operation %q", r.Operation)
	case r.Reservation == "":
		return nil, status.Error(codes.InvalidArgument, "an operation on a host needs Carrel's reservation; upgrade the agent")
	case r.Operation == "create" && !r.Calls:
		return nil, status.Error(codes.InvalidArgument, "a host needs an agent that answers requests (revision 5); upgrade the agent")
	}
	ru := &run{Operation: r.Operation, Params: p}
	if r.Operation == "delete" {
		// Carrel deletes the VM once the record is gone.
		ru.Answer = done
	}
	st.Runs[r.IdempotencyKey] = ru
	if err := s.save(st); err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	op := s.answer(ru, nil)
	op.IdempotencyKey = r.IdempotencyKey
	return op, nil
}

// answer is where run ru stands, given the answers of the get: the next
// requests while it runs, its outcome once done.
func (s *server) answer(ru *run, answers []*pluginpb.Answer) *pluginpb.Operation {
	if ru.Answer != nil {
		return ru.Answer
	}
	by := map[string]*pluginpb.Answer{}
	for _, a := range answers {
		by[a.Id] = a
	}
	machine := map[string]any{"name": "hello-" + ru.Params.Name}
	if ru.Params.CPU > 0 {
		machine["cpu"] = ru.Params.CPU
	}
	if ru.Params.MemoryMB > 0 {
		machine["memory_mb"] = ru.Params.MemoryMB
	}
	if ru.Params.DiskGB > 0 {
		machine["disk_gb"] = ru.Params.DiskGB
	}
	reqs := []*pluginpb.Request{request("vm", "machine_create", machine)}
	running := &pluginpb.Operation{State: "running", Progress: 10, Message: "making the VM", Requests: reqs}
	vm := by["vm"]
	switch {
	case vm == nil || vm.State == "running":
		return running
	case vm.State == "failed":
		// No VM was made: Carrel drops the record.
		return &pluginpb.Operation{State: "failed", Done: true, Error: vm.Error, ErrorCode: vm.ErrorCode, ErrorDetails: `{"made_nothing":true}`}
	}
	var made struct {
		Machine struct {
			VMID string `json:"vmid"`
		} `json:"machine"`
	}
	_ = json.Unmarshal([]byte(vm.Result), &made)
	ru.VMID = made.Machine.VMID
	reqs = append(reqs, request("greet", "guest", map[string]any{
		"machine": ru.VMID, "step": "greet", "input": map[string]any{"asked_by": "hello", "pause_seconds": ru.Params.PauseSeconds},
		"files": []any{map[string]any{"path": "/etc/hello/name", "content": ru.Params.Name + "\n", "mode": "0644"}},
	}))
	running.Requests, running.Progress, running.Message = reqs, 60, "greeting the host"
	g := by["greet"]
	switch {
	case g == nil || g.State == "running":
		return running
	case g.State == "failed":
		return &pluginpb.Operation{State: "failed", Done: true, Error: "the greeting failed: " + g.Error}
	}
	var out struct {
		ExitCode int            `json:"exit_code"`
		Output   string         `json:"output"`
		Report   map[string]any `json:"report"`
	}
	_ = json.Unmarshal([]byte(g.Result), &out)
	if out.ExitCode != 0 {
		return &pluginpb.Operation{State: "failed", Done: true, Error: fmt.Sprintf("the greeting exited %d: %s", out.ExitCode, out.Output)}
	}
	result, _ := json.Marshal(map[string]any{"vmid": ru.VMID, "greeting": out.Report["greeting"], "guest_hostname": out.Report["hostname"]})
	return &pluginpb.Operation{State: "succeeded", Done: true, Progress: 100, Result: string(result)}
}

func request(id, kind string, args map[string]any) *pluginpb.Request {
	b, _ := json.Marshal(args)
	return &pluginpb.Request{Id: id, Kind: kind, Args: string(b)}
}

func (s *server) GetOperation(_ context.Context, r *pluginpb.GetRequest) (*pluginpb.Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	ru, ok := st.Runs[r.IdempotencyKey]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "no operation %q", r.IdempotencyKey)
	}
	op := s.answer(ru, r.Answers)
	op.IdempotencyKey = r.IdempotencyKey
	if op.Done && ru.Answer == nil {
		// Done is kept, so a lost answer gets the same one again.
		ru.Answer = op
		if err := s.save(st); err != nil {
			return nil, status.Error(codes.Unavailable, err.Error())
		}
	}
	return op, nil
}

// Cancel answers with the run as it is: a VM being made is Carrel's to finish.
func (s *server) Cancel(ctx context.Context, r *pluginpb.CancelRequest) (*pluginpb.Operation, error) {
	return s.GetOperation(ctx, &pluginpb.GetRequest{IdempotencyKey: r.IdempotencyKey})
}

func (s *server) path() string { return filepath.Join(s.dir, "hello.json") }

func (s *server) load() (*state, error) {
	st := &state{Runs: map[string]*run{}}
	if s.dir == "" {
		return nil, errors.New("STATE_DIRECTORY is not set")
	}
	raw, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	return st, json.Unmarshal(raw, st)
}

// save replaces the state file: a power loss leaves the old one or the new.
func (s *server) save(st *state) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return durable.Write(s.path(), raw, 0o600)
}
