package discovery

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/RevoTale/no-js/v2/framework"
	frameworki18n "github.com/RevoTale/no-js/v2/framework/i18n"
	"github.com/RevoTale/no-js/v2/framework/metagen"
	"github.com/a-h/templ"
	"github.com/stretchr/testify/require"
)

type testRuntime[C any] struct {
	appContext C
}

func (runtime testRuntime[C]) AppContext() C {
	return runtime.appContext
}

func (testRuntime[C]) ResolveRoot(*http.Request) *url.URL {
	return nil
}

func (testRuntime[C]) I18n() *frameworki18n.Resolver {
	return nil
}

func (testRuntime[C]) IsPartialRequest(*http.Request) bool {
	return false
}

func (testRuntime[C]) RenderPage(*http.Request, http.ResponseWriter, templ.Component, metagen.Metadata) error {
	return nil
}

func (testRuntime[C]) RespondNotFound(http.ResponseWriter, *http.Request, framework.NotFoundContext) {
}

func (testRuntime[C]) RespondServerError(http.ResponseWriter, *http.Request, error) {}

func (testRuntime[C]) LogServerError(error) {}

func (testRuntime[C]) LogResolverTiming(framework.ResolverTiming) {}

func serveExact[C any](
	runtime framework.RuntimeContext[C],
	handlers []framework.RouteHandler[C],
	w http.ResponseWriter,
	r *http.Request,
) bool {
	for _, handler := range handlers {
		if handler.TryServe(runtime, w, r) {
			return true
		}
	}
	return false
}

func TestExactHandlersRobotsRendersDocument(t *testing.T) {
	t.Parallel()

	handler := &Bundle[*struct{}]{
		Robots: func(framework.RuntimeContext[*struct{}], *http.Request) (Robots, error) {
			return Robots{
				Rules: []RobotsRule{
					{
						UserAgent: "*",
						Allow:     []string{"/"},
					},
				},
				Sitemaps: []string{"https://example.com/sitemap-index.xml"},
			}, nil
		},
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://example.com/robots.txt", nil)
	served := serveExact(testRuntime[*struct{}]{}, ExactHandlers(handler), rec, req)

	require.True(t, served)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, defaultRobotsCachePolicy, rec.Header().Get("Cache-Control"))
	require.Contains(t, rec.Header().Get("Content-Type"), "text/plain")
	require.Contains(t, rec.Body.String(), "User-agent: *")
	require.Contains(t, rec.Body.String(), "Sitemap: https://example.com/sitemap-index.xml")
}

func TestExactHandlersSitemapIndexAndChunkFallback(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)
	generateCalls := 0
	handler := &Bundle[*struct{}]{
		Sitemaps: []SitemapRoute[*struct{}]{
			{
				RoutePattern: "/",
				Sitemap: func(framework.RuntimeContext[*struct{}], *http.Request) ([]SitemapEntry, error) {
					return []SitemapEntry{{URL: "https://example.com/"}}, nil
				},
				GenerateSitemaps: func(framework.RuntimeContext[*struct{}], *http.Request) ([]SitemapID, error) {
					generateCalls++
					return []SitemapID{
						{ID: "note-0", Location: "https://example.com/sitemap/note-0.xml"},
					}, nil
				},
				SitemapChunk: func(
					_ framework.RuntimeContext[*struct{}],
					_ *http.Request,
					id string,
				) ([]SitemapEntry, error) {
					require.Equal(t, "note-0", id)
					return []SitemapEntry{
						{
							URL:             "https://example.com/note/hello-world",
							LastModified:    &now,
							ChangeFrequency: "weekly",
						},
					}, nil
				},
			},
		},
	}

	recIndex := httptest.NewRecorder()
	reqIndex := httptest.NewRequest(http.MethodGet, "https://example.com/sitemap-index.xml", nil)
	servedIndex := serveExact(testRuntime[*struct{}]{}, ExactHandlers(handler), recIndex, reqIndex)
	require.True(t, servedIndex)
	require.Equal(t, http.StatusOK, recIndex.Code)
	require.Equal(t, defaultSitemapIndexCachePolicy, recIndex.Header().Get("Cache-Control"))
	require.Contains(t, recIndex.Body.String(), "<sitemapindex")
	require.Contains(t, recIndex.Body.String(), "https://example.com/sitemap.xml")
	require.Contains(t, recIndex.Body.String(), "https://example.com/sitemap/note-0.xml")
	require.Equal(t, 1, generateCalls)

	recLegacyIndex := httptest.NewRecorder()
	reqLegacyIndex := httptest.NewRequest(http.MethodGet, "https://example.com/sitemap-index", nil)
	servedLegacyIndex := serveExact(testRuntime[*struct{}]{}, ExactHandlers(handler), recLegacyIndex, reqLegacyIndex)
	require.True(t, servedLegacyIndex)
	require.Equal(t, http.StatusOK, recLegacyIndex.Code)
	require.Contains(t, recLegacyIndex.Body.String(), "<sitemapindex")
	require.Equal(t, 2, generateCalls)

	recChunk := httptest.NewRecorder()
	reqChunk := httptest.NewRequest(http.MethodGet, "https://example.com/sitemap/note-0.xml", nil)
	servedChunk := MaybeServeSitemapChunk(testRuntime[*struct{}]{}, handler, recChunk, reqChunk)
	require.True(t, servedChunk)
	require.Equal(t, http.StatusOK, recChunk.Code)
	require.Equal(t, defaultSitemapCachePolicy, recChunk.Header().Get("Cache-Control"))
	require.Contains(t, recChunk.Body.String(), "<urlset")
	require.Contains(t, recChunk.Body.String(), "https://example.com/note/hello-world")
	require.Contains(t, recChunk.Body.String(), now.Format(time.RFC3339))
	require.Equal(t, 2, generateCalls)
}

func TestMaybeServeSitemapChunkSkipsUnrelatedRequests(t *testing.T) {
	t.Parallel()

	generateCalls := 0
	handler := &Bundle[*struct{}]{
		Sitemaps: []SitemapRoute[*struct{}]{
			{
				RoutePattern: "/",
				GenerateSitemaps: func(framework.RuntimeContext[*struct{}], *http.Request) ([]SitemapID, error) {
					generateCalls++
					return []SitemapID{
						{ID: "note-0"},
					}, nil
				},
				SitemapChunk: func(framework.RuntimeContext[*struct{}], *http.Request, string) ([]SitemapEntry, error) {
					return nil, nil
				},
			},
		},
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://example.com/favicon.ico", nil)
	served := MaybeServeSitemapChunk(testRuntime[*struct{}]{}, handler, rec, req)

	require.False(t, served)
	require.Zero(t, generateCalls)
}

func TestExactHandlersSupportNestedDiscoveryRoutes(t *testing.T) {
	t.Parallel()

	handler := &Bundle[*struct{}]{
		Sitemaps: []SitemapRoute[*struct{}]{
			{
				RoutePattern: "/author/_param__slug",
				Sitemap: func(framework.RuntimeContext[*struct{}], *http.Request) ([]SitemapEntry, error) {
					return []SitemapEntry{{URL: "https://example.com/author/nina"}}, nil
				},
			},
		},
		Feeds: []FeedRoute[*struct{}]{
			{
				RoutePattern: "/author/_param__slug",
				Feed: func(framework.RuntimeContext[*struct{}], *http.Request) (FeedDocument, error) {
					return FeedDocument{
						Title:       "Author Feed",
						Link:        "https://example.com/author/nina",
						Description: "Latest author notes",
					}, nil
				},
			},
		},
	}

	recSitemap := httptest.NewRecorder()
	reqSitemap := httptest.NewRequest(http.MethodGet, "https://example.com/author/nina/sitemap.xml", nil)
	servedSitemap := serveExact(testRuntime[*struct{}]{}, ExactHandlers(handler), recSitemap, reqSitemap)
	require.True(t, servedSitemap)
	require.Equal(t, http.StatusOK, recSitemap.Code)
	require.Contains(t, recSitemap.Body.String(), "https://example.com/author/nina")

	recFeed := httptest.NewRecorder()
	reqFeed := httptest.NewRequest(http.MethodGet, "https://example.com/author/nina/feed.xml", nil)
	servedFeed := serveExact(testRuntime[*struct{}]{}, ExactHandlers(handler), recFeed, reqFeed)
	require.True(t, servedFeed)
	require.Equal(t, http.StatusOK, recFeed.Code)
	require.Contains(t, recFeed.Body.String(), "<title>Author Feed</title>")
	require.Contains(t, recFeed.Body.String(), "<link>https://example.com/author/nina</link>")
	require.NotContains(t, recFeed.Body.String(), "<atom:link")
}

func TestExactHandlersRequireDiscoverySuffixAfterOptionalCatchAll(t *testing.T) {
	t.Parallel()

	const pattern = "/docs/_optional_catchall__parts"
	handlers := ExactHandlers(&Bundle[struct{}]{
		Feeds: []FeedRoute[struct{}]{{
			RoutePattern: pattern,
			Feed: func(framework.RuntimeContext[struct{}], *http.Request) (FeedDocument, error) {
				return FeedDocument{Title: "Docs"}, nil
			},
		}},
		Sitemaps: []SitemapRoute[struct{}]{{
			RoutePattern: pattern,
			Sitemap: func(framework.RuntimeContext[struct{}], *http.Request) ([]SitemapEntry, error) {
				return []SitemapEntry{{URL: "https://example.com/docs"}}, nil
			},
		}},
	})

	for _, tc := range []struct {
		path string
		want string
	}{
		{"/docs", ""},
		{"/docs/a/b", ""},
		{"/docs%20/feed.xml", ""},
		{"/docs/a/myfeed.xml", ""},
		{"/docs/a/sitemap/part.xml", ""},
		{"/docs/feed.xml", "<rss"},
		{"/docs/a/b/feed.xml/", "<rss"},
		{"/docs/sitemap.xml", "<urlset"},
		{"/docs/a/b/sitemap-index.xml", "<sitemapindex"},
		{"/docs/a/sitemap-index", "<sitemapindex"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			served := serveExact(testRuntime[struct{}]{}, handlers, rec, req)
			require.Equal(t, tc.want != "", served)
			if served {
				require.Contains(t, rec.Body.String(), tc.want)
			}
		})
	}
}

func TestExactHandlersPreferStaticDiscoveryRoutes(t *testing.T) {
	t.Parallel()

	var bundle Bundle[struct{}]
	for _, pattern := range []string{"/author/_param__slug", "/author/staff"} {
		bundle.Feeds = append(bundle.Feeds, FeedRoute[struct{}]{
			RoutePattern: pattern,
			Feed: func(framework.RuntimeContext[struct{}], *http.Request) (FeedDocument, error) {
				return FeedDocument{Title: pattern}, nil
			},
		})
		bundle.Sitemaps = append(bundle.Sitemaps, SitemapRoute[struct{}]{
			RoutePattern: pattern,
			Sitemap: func(framework.RuntimeContext[struct{}], *http.Request) ([]SitemapEntry, error) {
				return []SitemapEntry{{URL: "https://example.com" + pattern}}, nil
			},
		})
	}

	handlers := ExactHandlers(&bundle)
	for _, endpoint := range []string{FeedPath, SitemapPath} {
		t.Run(endpoint, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/author/staff"+endpoint, nil)
			require.True(t, serveExact(testRuntime[struct{}]{}, handlers, rec, req))
			require.Contains(t, rec.Body.String(), "/author/staff")
		})
	}
}

func TestRenderFeedXMLOmitsWhitespaceSelfURL(t *testing.T) {
	t.Parallel()

	body, err := renderFeedXML(FeedDocument{SelfURL: " \t\n "})
	require.NoError(t, err)
	require.NotContains(t, body, "<atom:link")
}

func TestExactHandlersFeedRendersRSS(t *testing.T) {
	t.Parallel()

	publishedAt := time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)
	handler := &Bundle[*struct{}]{
		Feeds: []FeedRoute[*struct{}]{
			{
				RoutePattern: "/",
				Feed: func(framework.RuntimeContext[*struct{}], *http.Request) (FeedDocument, error) {
					return FeedDocument{
						Title:       "Example Feed",
						Link:        "https://example.com/",
						Description: "Latest posts",
						Language:    "en",
						SelfURL:     " https://example.com/feed.xml?locale=en&page=2 ",
						Items: []FeedItem{
							{
								Title:       "Hello",
								Link:        "https://example.com/note/hello",
								GUID:        "https://example.com/note/hello",
								Description: "Hello note",
								Author:      "Author",
								PublishedAt: &publishedAt,
								Categories:  []string{"go"},
							},
						},
					}, nil
				},
			},
		},
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://example.com/feed.xml?locale=en", nil)
	served := serveExact(testRuntime[*struct{}]{appContext: &struct{}{}}, ExactHandlers(handler), rec, req)

	require.True(t, served)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, defaultFeedCachePolicy, rec.Header().Get("Cache-Control"))
	require.Contains(t, rec.Header().Get("Content-Type"), "application/rss+xml")
	body := rec.Body.String()
	require.Contains(t, body, "<rss")
	require.Contains(t, body, "<title>Hello</title>")
	require.Contains(t, body,
		`<atom:link href="https://example.com/feed.xml?locale=en&amp;page=2" rel="self" type="application/rss+xml"/>`)
	require.False(t, strings.Contains(body, "<lastBuildDate></lastBuildDate>"))
}
