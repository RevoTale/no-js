package i18n

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMiddlewareRewriteAndContext(t *testing.T) {
	t.Parallel()

	resolver, err := NewResolver(Config{
		Locales:       []string{"en", "uk"},
		DefaultLocale: "en",
		PrefixMode:    PrefixAsNeeded,
	})
	require.NoError(t, err)

	var gotPath string
	var gotLocale string
	handler := Middleware(MiddlewareConfig{
		Resolver: resolver,
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotLocale = LocaleFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/uk/note/hello?x=1", nil)
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "/note/hello", gotPath)
	require.Equal(t, "uk", gotLocale)
}

func TestMiddlewareCanonicalRedirectAndUnknownLocale(t *testing.T) {
	t.Parallel()

	resolver, err := NewResolver(Config{
		Locales:       []string{"en", "uk"},
		DefaultLocale: "en",
		PrefixMode:    PrefixAsNeeded,
	})
	require.NoError(t, err)

	handler := Middleware(MiddlewareConfig{
		Resolver: resolver,
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	recRedirect := httptest.NewRecorder()
	reqRedirect := httptest.NewRequest(http.MethodGet, "/en/note/hello?x=1", nil)
	handler.ServeHTTP(recRedirect, reqRedirect)
	require.Equal(t, http.StatusPermanentRedirect, recRedirect.Code)
	require.Equal(t, "/note/hello?x=1", recRedirect.Header().Get("Location"))

	recNotFound := httptest.NewRecorder()
	reqNotFound := httptest.NewRequest(http.MethodGet, "/it/note/hello", nil)
	handler.ServeHTTP(recNotFound, reqNotFound)
	require.Equal(t, http.StatusNotFound, recNotFound.Code)
}

func TestMiddlewareEscapesRedirectPath(t *testing.T) {
	t.Parallel()

	const query = "?tag=a+b&tag=%23&next=%2fdocs"
	for _, tc := range []struct {
		mode PrefixMode
		from string
		to   string
	}{
		{PrefixAlways, "/note/C%23" + query, "/en/note/C%23" + query},
		{PrefixAsNeeded, "/en/note/why%3F" + query, "/note/why%3F" + query},
		{PrefixNever, "/uk/note/50%25", "/note/50%25"},
		{PrefixAlways, "/UK/note/a%20b%2523?", "/uk/note/a%20b%2523?"},
	} {
		t.Run(string(tc.mode)+tc.from, func(t *testing.T) {
			resolver, err := NewResolver(Config{
				Locales:       []string{"en", "uk"},
				DefaultLocale: "en",
				PrefixMode:    tc.mode,
			})
			require.NoError(t, err)
			handler := Middleware(MiddlewareConfig{Resolver: resolver})(http.NotFoundHandler())
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.from, nil))

			require.Equal(t, http.StatusPermanentRedirect, rec.Code)
			require.Equal(t, tc.to, rec.Header().Get("Location"))
		})
	}
}
