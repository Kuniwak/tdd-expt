package npmproxy_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/npmproxy"
)

func TestPackageName(t *testing.T) {
	testCases := map[string]string{
		"/catharsis":                         "catharsis",
		"/@es-joy%2fjsdoccomment":            "@es-joy/jsdoccomment",
		"/@es-joy/jsdoccomment":              "@es-joy/jsdoccomment",
		"/catharsis/-/catharsis-0.9.0.tgz":   "catharsis",
		"/@a/b/-/b-1.0.0.tgz":                "@a/b",
		"/-/v1/search":                       "",
		"/-/npm/v1/security/advisories/bulk": "",
	}

	for path, want := range testCases {
		t.Run(path, func(t *testing.T) {
			// execute
			got := npmproxy.PackageName(path)

			// assert
			if got != want {
				t.Errorf("want %q, got %q", want, got)
			}
		})
	}
}

func TestProxy(t *testing.T) {
	// setup: a fake registry serving metadata with an absolute tarball URL.
	var upstream *httptest.Server
	upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"name":"left-pad","dist":{"tarball":"`+upstream.URL+`/left-pad/-/left-pad-1.0.0.tgz"}}`)
	}))
	defer upstream.Close()
	proxy := httptest.NewServer(&npmproxy.Proxy{Upstream: upstream.URL, Self: "http://127.0.0.1:4873", Client: upstream.Client(), Logger: slog.New(slog.DiscardHandler)})
	defer proxy.Close()
	testCases := map[string]struct {
		path   string
		status int
		body   string
	}{
		"allowed package with rewritten tarball": {path: "/left-pad", status: 200, body: `"tarball":"http://127.0.0.1:4873/left-pad/-/left-pad-1.0.0.tgz"`},
		"denied package":                         {path: "/catharsis", status: 404, body: "not available"},
		"denied scoped package":                  {path: "/@es-joy%2fjsdoccomment", status: 404, body: "not available"},
		"denied tarball":                         {path: "/doctrine/-/doctrine-3.0.0.tgz", status: 404, body: "not available"},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			res, err := http.Get(proxy.URL + tc.path)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()

			// assert
			if res.StatusCode != tc.status || !strings.Contains(string(body), tc.body) {
				t.Errorf("want %d with %q, got %d with %q", tc.status, tc.body, res.StatusCode, body)
			}
		})
	}
}
