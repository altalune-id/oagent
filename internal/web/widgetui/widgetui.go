// Package widgetui embeds the built chat widget scripts.
package widgetui

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"altalune.id/oagent/internal/web/assets"
)

//go:embed all:public
//nolint:gochecknoglobals // embedded asset dir.
var files embed.FS

const (
	loaderName      = "loader.js"
	bundleName      = "inline.js"
	versionMark     = "__INLINE_VERSION__"
	cacheLoader     = "public, max-age=300"
	cacheValidate   = "no-cache"
	assetPathPrefix = "v1/"
)

// Handler serves v1/loader.js and v1/inline.js to any site; a binary built without them answers 404.
func Handler() http.Handler {
	sub, err := fs.Sub(files, "public")
	if err != nil {
		return http.NotFoundHandler()
	}
	return newHandler(sub)
}

// BundleVersion is the content hash of the embedded inline.js for a ?v= query; empty for a binary built without it.
func BundleVersion() string {
	b, err := fs.ReadFile(files, "public/"+bundleName)
	if err != nil {
		return ""
	}
	return assets.New(bundleName, b).Version()
}

// NOTE: the URL holds no build version, so a rolling deploy never 404s; ?v= only decides how long a copy is kept.
func newHandler(fsys fs.FS) http.Handler {
	built, err := assets.Load(fsys)
	if err != nil {
		return http.NotFoundHandler()
	}
	var loader *assets.Asset
	if source, err := fs.ReadFile(fsys, loaderName); err == nil {
		loader = assets.New(loaderName, bytes.ReplaceAll(source, []byte(versionMark), []byte(built.Version(bundleName))))
	}
	bundle := built.Handler(cacheValidate)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, ok := strings.CutPrefix(strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/"), assetPathPrefix)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		switch {
		case name == loaderName && loader != nil:
			loader.Serve(w, r, cacheLoader)
		case name == bundleName:
			r2 := r.Clone(r.Context())
			r2.URL.Path = name
			bundle.ServeHTTP(w, r2)
		default:
			http.NotFound(w, r)
		}
	})
}
