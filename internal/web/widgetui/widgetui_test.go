package widgetui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func built() fstest.MapFS {
	return fstest.MapFS{
		"loader.js":    {Data: []byte(`load("inline.js?v=__INLINE_VERSION__")`)},
		"inline.js":    {Data: []byte(strings.Repeat("window.x=1;", 200))},
		"inline.js.gz": {Data: []byte("squeezed")},
		".gitkeep":     {Data: nil},
	}
}

type broken struct{}

func (broken) Open(string) (fs.File, error) { return nil, fs.ErrPermission }

func get(h http.Handler, target string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAssets_AreTypedCachedAndOpenToAnySite(t *testing.T) {
	h := newHandler(built())

	loader := get(h, "/v1/loader.js")
	require.Equal(t, http.StatusOK, loader.Code)
	assert.Equal(t, "public, max-age=300", loader.Header().Get("Cache-Control"))
	assert.NotContains(t, loader.Body.String(), "__INLINE_VERSION__")
	_, version, ok := strings.Cut(strings.TrimSuffix(loader.Body.String(), `")`), "?v=")
	require.True(t, ok)
	require.NotEmpty(t, version)

	bundle := get(h, "/v1/inline.js?v="+version)
	require.Equal(t, http.StatusOK, bundle.Code)
	assert.Equal(t, "public, max-age=31536000, immutable", bundle.Header().Get("Cache-Control"))

	for _, stale := range []string{"/v1/inline.js", "/v1/inline.js?v=older"} {
		assert.Equal(t, "no-cache", get(h, stale).Header().Get("Cache-Control"), stale)
	}
	for _, r := range []*httptest.ResponseRecorder{loader, bundle} {
		assert.Contains(t, r.Header().Get("Content-Type"), "javascript")
		assert.Equal(t, "*", r.Header().Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "nosniff", r.Header().Get("X-Content-Type-Options"))
		assert.NotEmpty(t, r.Header().Get("ETag"))
	}
	assert.Equal(t, http.StatusNotModified, get(h, "/v1/loader.js", "If-None-Match", loader.Header().Get("ETag")).Code)
	assert.Equal(t, "gzip", get(h, "/v1/inline.js", "Accept-Encoding", "gzip").Header().Get("Content-Encoding"))
}

func TestAssets_ServeNothingElse(t *testing.T) {
	h := newHandler(built())
	for _, path := range []string{"/v1/.gitkeep", "/v1/", "/v1", "/loader.js", "/v2/loader.js", "/v1/../v1/inline.js.gz", "/v1/nope.js"} {
		assert.Equal(t, http.StatusNotFound, get(h, path).Code, path)
	}
	assert.Equal(t, http.StatusNotFound, get(newHandler(fstest.MapFS{}), "/v1/loader.js").Code, "an unbuilt binary")
}

func TestEmbedded_AnswersWhetherOrNotItWasBuilt(t *testing.T) {
	got := get(Handler(), "/v1/inline.js")
	if BundleVersion() == "" {
		assert.Equal(t, http.StatusNotFound, got.Code, "a binary built without make ui")
		return
	}
	require.Equal(t, http.StatusOK, got.Code)
	assert.Equal(t, `"`+BundleVersion()+`"`, got.Header().Get("ETag"))
	assert.Contains(t, get(Handler(), "/v1/loader.js").Body.String(), "inline.js?v="+BundleVersion())
}

func TestAssets_ATreeThatCannotBeReadServesNothing(t *testing.T) {
	h := newHandler(broken{})
	assert.Equal(t, http.StatusNotFound, get(h, "/v1/loader.js").Code)
}
