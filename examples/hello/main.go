package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/zyx-tw/carrel-plugins/sdk/serve"
)

func main() {
	socket := flag.String("socket", "", "listen on this unix socket instead of the one systemd passes")
	flag.Parse()
	l, err := serve.Listener("hello", *socket)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := serve.Serve(l, newServer(os.Getenv("STATE_DIRECTORY"))); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
