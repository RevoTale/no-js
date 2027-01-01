# Developing `no-js`

This guide is for contributors working on the framework itself.

## Repository Shape

```text
no-js/
  cmd/
    no-js/
  framework/
    discovery/
    engine/
    httpserver/
    i18n/
    metagen/
    router/
    staticassets/
  internal/
    bundler/
      approutegen/
      i18nkeygen/
      staticassets/
      templgen/
    filesystem/
    projectlayout/
```

## Boundary Rules

- Public runtime packages live under `framework/*`.
- Build-time implementation lives under `internal/*`.
- Public runtime packages must not import `internal/bundler/*`.
- The generator must stay module-aware: framework imports come from
  `github.com/RevoTale/no-js/v2`, while consuming-app imports are resolved from
  the target app module.
- The supported public CLI entrypoint is `cmd/no-js`, and app-facing docs should prefer `tool` directives plus `go tool no-js ...`.
- Keep the repository library-focused. Do not reintroduce product-specific app
  code here.

## Public Mental Model

The framework should preserve this app-facing integration shape:

```go
handler, err := httpserver.NewApp(httpserver.Config[*view.Context]{
	App: generated.Bundle(appContext),
})
```

That implies:

- the generator produces the `App Bundle`
- the consuming app owns `appContext`
- `Custom Config` stays an escape hatch, not the primary integration path

## Main Implementation Areas

- `framework/httpserver`
  Runtime HTTP assembly, happy-path defaults, and app integration.
- `framework/discovery`
  Transport and serialization for `robots.txt`, sitemap endpoints, and RSS.
- `internal/projectlayout`
  Build-time layout defaults and `no-js.bundle.yaml` resolution.
- `internal/bundler/approutegen`
  Route discovery and generated contracts.
- `internal/bundler/clientassets`
  Client Asset discovery, source-adjacent helpers, route bundle planning, and
  script staging.
- `internal/bundler/staticassets`
  Asset processing, hashing, and manifest generation.

## Validation Loop

Use the framework Taskfile:

```bash
task fix
task validate
task test
```

## Updating Go Dependencies

Renovate filters Go updates by the `go` directive in each module. Review
dependencies that require a newer toolchain when planning a Go version change.
The test apps use `replace github.com/RevoTale/no-js/v2 => ../../..`, so
Renovate skips only that local dependency in the fixtures.

After upgrading framework dependencies, run `task deps:fixtures` before
`task test`. Each test app imports generated packages that are absent from a
fresh checkout. The task generates them in temporary copies, runs `go mod tidy`,
and copies back only `go.mod` and `go.sum`. Review those files with the root
module changes.

## Documentation Rules

- Keep `README.md` focused on using `no-js` in an app.
- Use `docs/app/overview.md` as the routing page for app-consumer docs.
- Keep app-consumer docs under `docs/app/`.
- Keep app reference pages under `docs/app/reference/`.
- Keep symptom-first fixes under `docs/app/troubleshooting.md`.
- Keep framework-contributor docs under `docs/framework/`.
- Keep app-facing asset usage in `docs/app/features/static-assets.md`, public
  asset behavior in `docs/app/reference/asset-pipeline.md`, and implementation
  notes in `docs/framework/client-assets-pipeline.md`.
- Put field-level contract truth on exported Go types and focused reference
  docs, not in long README inventories.

## Runtime allocation checks

Use `task perf:bench` for gzip and i18n allocation measurements,
`task perf:css-probe` to compare constant CSS generation with upstream templ,
and `task perf:race` for race checks on page loading, request caching,
gzip responses, i18n, and E2E server logs. See
[the memory investigation](performance/2026-10-25-memory.md) for the measured
baseline, ownership boundaries, and RSS limitations.

For deeper hot-path checks, use `task perf:hotpaths`, `task perf:metadata`,
`task perf:classes`, `task perf:binary-assets`, and `task perf:generator-test`.
The generated class-name helper preserves upstream behavior by falling back for
complex inputs; avoid extending its fast path without differential tests and
before/after allocation measurements.
