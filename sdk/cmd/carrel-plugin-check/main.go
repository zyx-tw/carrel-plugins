// Command carrel-plugin-check checks a plugin archive the way Carrel and the
// registry do: the archive holds one program named plugin at its top, the
// program answers the protocol on a socket, and its Describe follows the
// contract. It prints what the plugin declares as JSON.
//
//	carrel-plugin-check -archive tag.tar.gz -name tag -version 0.1.0
//	carrel-plugin-check -socket /run/carrel/plugins/tag.sock
//
// With -archive it unpacks the archive into a new directory, starts the
// program with -socket, checks it and stops it. The program runs as you, with
// your network: check only an archive you would run.
package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/zyx-tw/carrel-plugins/sdk/contract"
	"github.com/zyx-tw/carrel-plugins/sdk/pluginpb"
)

// Report is what the command prints.
type Report struct {
	Name      string   `json:"name"`
	Version   string   `json:"version"`
	Contract  uint32   `json:"contract"`
	Tools     []string `json:"tools"`
	Supported bool     `json:"supported"`
	Reason    string   `json:"reason,omitempty"`
	SHA256    string   `json:"sha256,omitempty"`
	Problems  []string `json:"problems"`
}

func main() {
	archive := flag.String("archive", "", "a plugin archive (.tar.gz) to unpack, start and check")
	socket := flag.String("socket", "", "the socket of a plugin that already runs")
	name := flag.String("name", "", "the name the plugin must report")
	version := flag.String("version", "", "the version the plugin must report")
	sum := flag.String("sha256", "", "with -archive: the SHA-256 the archive must have")
	flag.Parse()
	r, err := run(*archive, *socket, *name, *version, *sum)
	if err != nil {
		fmt.Fprintln(os.Stderr, "carrel-plugin-check:", err)
		os.Exit(2)
	}
	out, _ := json.MarshalIndent(r, "", "  ")
	fmt.Println(string(out))
	if len(r.Problems) > 0 {
		os.Exit(1)
	}
}

func run(archive, socket, name, version, sum string) (*Report, error) {
	if (archive == "") == (socket == "") {
		return nil, errors.New("give -archive or -socket")
	}
	var digest string
	if archive != "" {
		dir, err := os.MkdirTemp("", "carrel-plugin-check-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		if digest, err = unpack(archive, dir); err != nil {
			return nil, err
		}
		if sum != "" && sum != digest {
			return &Report{SHA256: digest, Problems: []string{fmt.Sprintf("the archive's SHA-256 is %s, not %s", digest, sum)}}, nil
		}
		socket = filepath.Join(dir, "plugin.sock")
		state := filepath.Join(dir, "state")
		if err := os.Mkdir(state, 0o700); err != nil {
			return nil, err
		}
		cmd := exec.Command(filepath.Join(dir, "plugin"), "-socket", socket)
		cmd.Env = append(os.Environ(), "STATE_DIRECTORY="+state)
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Start(); err != nil {
			return nil, fmt.Errorf("start the plugin: %w", err)
		}
		defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
		if err := waitFor(socket, 10*time.Second); err != nil {
			return nil, err
		}
	}
	r, err := check(socket, name, version)
	if r != nil {
		r.SHA256 = digest
	}
	return r, err
}

// unpack writes the archive's one file, plugin, into dir and returns the
// archive's SHA-256.
func unpack(archive, dir string) (string, error) {
	f, err := os.Open(archive)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	z, err := gzip.NewReader(io.TeeReader(f, h))
	if err != nil {
		return "", fmt.Errorf("the archive is not a .tar.gz: %w", err)
	}
	tr := tar.NewReader(z)
	found := false
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("the archive is not a .tar.gz: %w", err)
		}
		if filepath.Clean(hdr.Name) != "plugin" || hdr.Typeflag != tar.TypeReg {
			return "", fmt.Errorf("the archive holds %q: it must hold one program named plugin at its top", hdr.Name)
		}
		out, err := os.OpenFile(filepath.Join(dir, "plugin"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(out, tr)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return "", err
		}
		found = true
	}
	if !found {
		return "", errors.New("the archive holds no program named plugin")
	}
	if _, err := io.Copy(io.Discard, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func waitFor(path string, limit time.Duration) error {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
	}
	return fmt.Errorf("the plugin opened no socket in %s", limit)
}

func check(socket, name, version string) (*Report, error) {
	conn, err := grpc.NewClient("unix://"+socket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	c := pluginpb.NewPluginClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	d, err := c.Describe(ctx, &pluginpb.DescribeRequest{})
	if err != nil {
		return nil, fmt.Errorf("Describe: %w", err)
	}
	p, err := c.Probe(ctx, &pluginpb.ProbeRequest{})
	if err != nil {
		return nil, fmt.Errorf("Probe: %w", err)
	}
	r := &Report{Name: d.GetName(), Version: d.GetVersion(), Contract: d.GetContract(), Supported: p.GetSupported(),
		Reason: p.GetReason(), Tools: []string{}, Problems: []string{}}
	for _, op := range d.GetOperations() {
		r.Tools = append(r.Tools, d.GetName()+"_"+op.GetName())
	}
	for _, e := range contract.Check(d) {
		r.Problems = append(r.Problems, e.Error())
	}
	if name != "" && d.GetName() != name {
		r.Problems = append(r.Problems, fmt.Sprintf("the plugin reports name %q, not %q", d.GetName(), name))
	}
	if version != "" && d.GetVersion() != version {
		r.Problems = append(r.Problems, fmt.Sprintf("the plugin reports version %q, not %q", d.GetVersion(), version))
	}
	return r, nil
}
