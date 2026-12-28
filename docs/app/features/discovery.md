# Discovery

Use this guide when your app needs `robots.txt`, RSS feeds, or XML sitemaps.

## What This Feature Does

Discovery conventions let your app return structured data while the framework
owns routing, serialization, and cache headers.

Reserved files under `web/routes`:

- `robots.go`
- `feed.go`
- `sitemap.go`

`feed.go` and `sitemap.go` may live at the route root or inside nested
non-slot route directories.

## File To Endpoint Mapping

- `web/routes/robots.go` -> `/robots.txt`
- `web/routes/feed.go` -> `/feed.xml`
- `web/routes/sitemap.go` -> `/sitemap.xml` and `/sitemap-index.xml`
- `web/routes/author/_param__slug/feed.go` -> `/author/:slug/feed.xml`
- `web/routes/notes/sitemap.go` -> `/notes/sitemap.xml` and nested sitemap
  index endpoints

For `web/routes/docs/_catchall__parts/feed.go`, `/docs/a/b/feed.xml` serves
RSS and `/docs/a/b` stays available to the page. The catch-all needs at least
one segment before `feed.xml`. Use `_optional_catchall__parts` to also serve
`/docs/feed.xml`. The same rule applies to sitemaps and their indexes.

If both `author/staff/feed.go` and `author/_param__slug/feed.go` exist,
`/author/staff/feed.xml` uses the static route.

## Feed Example

```go
func Feed(
	runtimeCtx framework.RuntimeContext[*view.Context],
	r *http.Request,
) (discovery.FeedDocument, error) {
	return discovery.FeedDocument{
		Title:       "Notes",
		Link:        "https://example.com/notes",
		Description: "Latest notes",
	}, nil
}
```

Placed at `web/routes/feed.go`, this serves `/feed.xml`.
`Link` points to the notes page. To include an Atom self link, set `SelfURL`
to the feed URL, such as `https://example.com/feed.xml`. An empty or
whitespace-only `SelfURL` omits the self link.

## Sitemap Example

Static sitemaps return `[]discovery.SitemapEntry`:

```go
func Sitemap(
	runtimeCtx framework.RuntimeContext[*view.Context],
	r *http.Request,
) ([]discovery.SitemapEntry, error) {
	return []discovery.SitemapEntry{
		{URL: "https://example.com/"},
		{URL: "https://example.com/notes"},
	}, nil
}
```

Large sitemaps can opt into chunk generation:

```go
func GenerateSitemaps(runtimeCtx framework.RuntimeContext[*view.Context], r *http.Request) ([]discovery.SitemapID, error)
func SitemapChunk(runtimeCtx framework.RuntimeContext[*view.Context], r *http.Request, id string) ([]discovery.SitemapEntry, error)
```

The framework serves chunk requests at `/sitemap/[id].xml` under the matched
route.

## `robots.txt`

`robots.go` returns `discovery.Robots`. The framework renders the text output.

Use it when you want the app to own allow/disallow rules but keep the transport
and serialization in one place.

## Caveat For Dynamic Nested Discovery

Nested discovery callbacks are still request-based. If the route is dynamic, the
callback reads what it needs from the request path or from app-owned helpers.

## Related Docs

- [Site Resolution](site-resolution.md)
- [HTTP Server and Runtime](httpserver-and-runtime.md)
- [Troubleshooting](../troubleshooting.md)
