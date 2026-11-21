// Command npmproxy runs the npm registry proxy with the denylist.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/npmproxy"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:4873", "address to listen on")
	upstream := flag.String("upstream", "https://registry.npmjs.org", "registry to forward to")
	self := flag.String("self", "http://127.0.0.1:4873", "URL clients use to reach this proxy")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	p := &npmproxy.Proxy{Upstream: *upstream, Self: *self, Client: http.DefaultClient, Logger: logger}
	logger.Info("listening", "addr", *listen)
	if err := http.ListenAndServe(*listen, p); err != nil {
		logger.Error("serve", "error", err)
		os.Exit(1)
	}
}
