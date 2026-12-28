# App Migrations

Use this page when upgrading an app between `no-js` versions.

Migration guides are ordered with the highest target version first. Files under
`docs/app/migrations/` are named by source and target version. A `next` target is
temporary and must be renamed to the concrete release version after release.

## v2.1.1

- [v2.1.0 to v2.1.1: Correct Go Module Path](migrations/v2.1.0-to-v2.1.1.md)
  Add `/v2` to module, import, and tool paths, then regenerate with the pinned
  release. If you used a local checkout, remove its placeholder requirement
  together with the old replacement.

- [v1.3.0 to v2.1.1: Go Module Path, System Pages, Templ CSS, and App Shape](migrations/v1.3.0-to-v2.1.1.md)
  Move imports and tools to `/v2`. Update the view package, 404 resolvers,
  custom 500 page, and templ CSS settings. Check the allowed files under
  `web/routes` and `web/components` before regenerating.
