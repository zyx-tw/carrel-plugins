// Command notes is the example plugin of the Carrel plugin SDK: a member
// keeps one short note on each of their machines, and reads it back.
//
// It needs no Proxmox VE token and no network. Its runs and notes live in one
// file of $STATE_DIRECTORY, so a restart loses nothing and a resent request
// gets the same answer.
package main

import (
	"context"
	"encoding/json"
	"errors"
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
	setSchema = `{"type":"object","properties":{"machine":{"type":"string"},"text":{"type":"string","maxLength":200}},"required":["machine","text"],"additionalProperties":false}`
	getSchema = `{"type":"object","properties":{"machine":{"type":"string"}},"required":["machine"],"additionalProperties":false}`
)

// state is everything the plugin keeps: each run by its idempotency key,
// and each machine's note.
type state struct {
	Runs  map[string]run    `json:"runs"`
	Notes map[string]string `json:"notes"`
}

// run is one operation that changed something, and its answer.
type run struct {
	Operation string              `json:"operation"`
	Answer    *pluginpb.Operation `json:"answer"`
}

type server struct {
	pluginpb.UnimplementedPluginServer
	dir string
	mu  sync.Mutex
}

func newServer(dir string) *server { return &server{dir: dir} }

func (s *server) Describe(context.Context, *pluginpb.DescribeRequest) (*pluginpb.DescribeResponse, error) {
	return &pluginpb.DescribeResponse{
		Name: "notes", Version: version, Contract: contract.Revision,
		Operations: []*pluginpb.OperationType{
			{Name: "set", Description: "Keep a short note on your machine, replacing the one before.", ParamsSchema: setSchema, Member: true},
			{Name: "get", Description: "Read the note on your machine.", ParamsSchema: getSchema, Member: true, ReadOnly: true},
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
	// A key seen before gets its first answer, before any other check.
	if done, ok := st.Runs[r.IdempotencyKey]; ok {
		if done.Operation != r.Operation {
			return nil, status.Error(codes.FailedPrecondition, "this key was used for another operation")
		}
		return done.Answer, nil
	}
	var p struct {
		Machine string  `json:"machine"`
		Text    *string `json:"text"`
	}
	if err := json.Unmarshal([]byte(r.Params), &p); err != nil || p.Machine == "" {
		return nil, status.Error(codes.InvalidArgument, "params need a machine")
	}
	op := &pluginpb.Operation{IdempotencyKey: r.IdempotencyKey, State: "succeeded", Done: true, Progress: 100}
	switch r.Operation {
	case "get":
		result, _ := json.Marshal(map[string]string{"note": st.Notes[p.Machine]})
		op.Result = string(result)
		// A read changes nothing, so it keeps no run.
		return op, nil
	case "set":
		if p.Text == nil {
			return nil, status.Error(codes.InvalidArgument, "set needs text")
		}
		op.Result = `{}`
		if r.DryRun {
			return op, nil
		}
		st.Notes[p.Machine] = *p.Text
	default:
		return nil, status.Errorf(codes.InvalidArgument, "no operation %q", r.Operation)
	}
	st.Runs[r.IdempotencyKey] = run{Operation: r.Operation, Answer: op}
	if err := s.save(st); err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	return op, nil
}

func (s *server) GetOperation(_ context.Context, r *pluginpb.GetRequest) (*pluginpb.Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	if done, ok := st.Runs[r.IdempotencyKey]; ok {
		return done.Answer, nil
	}
	return nil, status.Errorf(codes.NotFound, "no operation %q", r.IdempotencyKey)
}

// Cancel answers with the run as it is: every run here is done at once.
func (s *server) Cancel(ctx context.Context, r *pluginpb.CancelRequest) (*pluginpb.Operation, error) {
	return s.GetOperation(ctx, &pluginpb.GetRequest{IdempotencyKey: r.IdempotencyKey})
}

func (s *server) path() string { return filepath.Join(s.dir, "notes.json") }

func (s *server) load() (*state, error) {
	st := &state{Runs: map[string]run{}, Notes: map[string]string{}}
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
