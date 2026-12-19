// Package serve runs a plugin's gRPC server on the socket that systemd
// passes as file descriptor 3, or on a socket path for a test run.
//
// Carrel writes the systemd units of a plugin (spec/README.md, "How a plugin
// runs"): a socket unit that listens on /run/carrel/plugins/<name>.sock and a
// service unit that starts the plugin with that socket as fd 3. A plugin
// never opens the socket itself on a node.
package serve

import (
	"errors"
	"net"
	"os"
	"strconv"

	"google.golang.org/grpc"

	"github.com/zyx-tw/carrel-plugins/sdk/pluginpb"
)

// Listener returns the socket to serve on: a new unix socket at path when
// path is set, else the one systemd passed to this process for the plugin
// called name.
func Listener(name, path string) (net.Listener, error) {
	if path != "" {
		return net.Listen("unix", path)
	}
	if os.Getenv("LISTEN_FDS") != "1" || os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) {
		return nil, errors.New("no socket from systemd (LISTEN_FDS=1) and no -socket")
	}
	return net.FileListener(os.NewFile(3, "carrel-plugin-"+name+".socket"))
}

// Serve answers the plugin protocol on l with srv until l closes.
func Serve(l net.Listener, srv pluginpb.PluginServer) error {
	g := grpc.NewServer()
	pluginpb.RegisterPluginServer(g, srv)
	return g.Serve(l)
}
