// Package npmproxy is the npm registry proxy that denies the existing JSDoc
// type expression parsers (formal-plan.md 3.6, DR-033). Packages that depend
// on a denied package fail to install too, since npm must fetch the denied
// package through the proxy.
package npmproxy

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Denied lists the denied package names.
var Denied = []string{
	"jsdoctypeparser",
	"catharsis",
	"doctrine",
	"jsdoc-type-pratt-parser",
	"@es-joy/jsdoccomment",
	"jsdoc",
}

// Proxy forwards npm registry requests to Upstream, rewriting tarball URLs to
// point back at Self, and answers 404 for denied packages.
type Proxy struct {
	Upstream string // e.g. https://registry.npmjs.org
	Self     string // e.g. http://127.0.0.1:4873
	Client   *http.Client
	Logger   *slog.Logger
}

// PackageName returns the package a registry path refers to: "/name",
// "/@scope/name", "/@scope%2fname", or a tarball path under one of them.
// Paths starting with "/-/" name no package.
func PackageName(path string) string {
	p, err := url.PathUnescape(strings.TrimPrefix(path, "/"))
	if err != nil || p == "" || strings.HasPrefix(p, "-/") {
		return ""
	}
	parts := strings.Split(p, "/")
	if strings.HasPrefix(parts[0], "@") && len(parts) >= 2 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := PackageName(r.URL.EscapedPath())
	if slices.Contains(Denied, name) {
		p.Logger.Info("denied", "method", r.Method, "path", r.URL.Path, "package", name)
		http.Error(w, fmt.Sprintf("package %s is not available", name), http.StatusNotFound)
		return
	}
	p.Logger.Info("forward", "method", r.Method, "path", r.URL.Path, "package", name)
	req, err := http.NewRequestWithContext(r.Context(), r.Method, p.Upstream+r.URL.RequestURI(), r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	for _, h := range []string{"Accept", "Content-Type", "Npm-Command", "User-Agent"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	res, err := p.Client.Do(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if strings.Contains(res.Header.Get("Content-Type"), "json") {
		body = bytes.ReplaceAll(body, []byte(p.Upstream+"/"), []byte(p.Self+"/"))
	}
	if ct := res.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(body)
}
