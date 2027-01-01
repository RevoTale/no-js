package httpserver

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/textproto"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func getGzipResponse(t *testing.T, server *httptest.Server, req *http.Request) (*http.Response, []byte) {
	t.Helper()
	// Request gzip explicitly so the transport leaves the response bytes intact.
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := server.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res, body
}

func TestGzipResponseFileRanges(t *testing.T) {
	const content = "0123456789"
	const assetPath = "/assets/abc123/file.txt"
	publicDir, staticDir := t.TempDir(), t.TempDir()
	for _, dir := range []string{publicDir, staticDir} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "file.txt"), []byte(content), 0o600))
	}
	manifest := filepath.Join(staticDir, "manifest.json")
	require.NoError(t, os.WriteFile(manifest, []byte(`{"version":1,"hash":"abc123"}`), 0o600))
	handler, err := NewApp(Config[*struct{}]{
		App: AppBundle[*struct{}]{Context: &struct{}{}},
		Custom: CustomConfig{
			PublicFiles:  &PublicFilesConfig{Dir: publicDir},
			StaticAssets: &StaticAssetsConfig{ManifestPath: manifest, URLPrefix: "/assets/"},
		},
	})
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	defer server.Close()

	for _, path := range []string{"/file.txt", assetPath} {
		t.Run("single range"+path, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+path, nil)
			require.NoError(t, err)
			req.Header.Set("Range", "bytes=2-5")
			res, body := getGzipResponse(t, server, req)
			require.Equal(t, http.StatusPartialContent, res.StatusCode)
			require.Empty(t, res.Header.Get("Content-Encoding"))
			require.Contains(t, res.Header.Get("Vary"), "Accept-Encoding")
			require.Equal(t, "bytes 2-5/10", res.Header.Get("Content-Range"))
			require.Equal(t, int64(4), res.ContentLength)
			require.Equal(t, "2345", string(body))
		})
	}

	t.Run("multipart static asset", func(t *testing.T) {
		// Some toolchains default to one range for Go 1.25 modules.
		// Allow exactly two in this subtest so net/http emits a multipart response.
		t.Setenv("GODEBUG", os.Getenv("GODEBUG")+",httpservecontentmaxranges=2")
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+assetPath, nil)
		require.NoError(t, err)
		req.Header.Set("Range", "bytes=0-1,6-8")
		res, body := getGzipResponse(t, server, req)
		require.Equal(t, http.StatusPartialContent, res.StatusCode)
		require.Empty(t, res.Header.Get("Content-Encoding"))
		require.Empty(t, res.Header.Get("Content-Range"))
		mediaType, params, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
		require.NoError(t, err)
		require.Equal(t, "multipart/byteranges", mediaType)
		reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		for _, want := range []struct{ span, data string }{{"bytes 0-1/10", "01"}, {"bytes 6-8/10", "678"}} {
			part, err := reader.NextPart()
			require.NoError(t, err)
			require.Equal(t, want.span, part.Header.Get("Content-Range"))
			data, err := io.ReadAll(part)
			require.NoError(t, err)
			require.Equal(t, want.data, string(data))
		}
		_, err = reader.NextPart()
		require.ErrorIs(t, err, io.EOF)
	})

	t.Run("stale If-Range returns the full file", func(t *testing.T) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/file.txt", nil)
		require.NoError(t, err)
		req.Header.Set("Range", "bytes=2-5")
		req.Header.Set("If-Range", `"old"`)
		res, body := getGzipResponse(t, server, req)
		require.Equal(t, http.StatusOK, res.StatusCode)
		require.Empty(t, res.Header.Get("Content-Range"))
		require.Equal(t, "gzip", res.Header.Get("Content-Encoding"))
		require.Equal(t, content, ungzipBody(t, body))
	})
}

func TestGzipResponseEarlyHints(t *testing.T) {
	t.Parallel()

	links := []string{"</style.css>; rel=preload; as=style", "</logo.png>; rel=preload; as=image"}
	handler, err := NewApp(Config[*struct{}]{
		App: AppBundle[*struct{}]{Context: &struct{}{}},
		Custom: CustomConfig{ExtraRoutes: func(mux *http.ServeMux) error {
			mux.HandleFunc("/hints", func(w http.ResponseWriter, _ *http.Request) {
				for _, link := range links {
					w.Header().Set("Link", link)
					w.WriteHeader(http.StatusEarlyHints)
				}
				w.Header().Del("Link")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(w, "retry")
			})
			return nil
		}},
	})
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	defer server.Close()

	var hints []string
	trace := &httptrace.ClientTrace{Got1xxResponse: func(code int, header textproto.MIMEHeader) error {
		if code == http.StatusEarlyHints {
			hints = append(hints, header.Get("Link"))
		}
		return nil
	}}
	ctx := httptrace.WithClientTrace(t.Context(), trace)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/hints", nil)
	require.NoError(t, err)
	res, body := getGzipResponse(t, server, req)
	require.Equal(t, links, hints)
	require.Equal(t, http.StatusServiceUnavailable, res.StatusCode)
	require.Empty(t, res.Header.Get("Link"))
	require.Equal(t, "gzip", res.Header.Get("Content-Encoding"))
	require.Equal(t, "retry", ungzipBody(t, body))
}

func TestGzipResponseBodylessStatuses(t *testing.T) {
	t.Parallel()

	for _, status := range []int{
		http.StatusSwitchingProtocols, http.StatusNoContent, http.StatusResetContent, http.StatusNotModified,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			handler := withGzipCompression(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				w.WriteHeader(http.StatusOK)
			}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Accept-Encoding", "gzip")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			require.Equal(t, status, rec.Code)
			require.Empty(t, rec.Header().Get("Content-Encoding"))
			require.Empty(t, rec.Body.Bytes())
		})
	}
}
