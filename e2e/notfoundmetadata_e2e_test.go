package e2e

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNotFoundMetadataFixtureApp(t *testing.T) {
	report := loadNotFoundMetadataFixture(t)

	require.Equal(t, 200, report.Home.Status)
	require.Contains(t, report.Home.Body, `<title data-metagen-managed="true">Not Found Metadata Home</title>`)

	require.Equal(t, 404, report.RootMissing.Status)
	require.Contains(t, report.RootMissing.Body, `id="root-not-found"`)
	require.Contains(t, report.RootMissing.Body, `Root missing /missing`)
	require.Contains(t, report.RootMissing.Body, `<title data-metagen-managed="true">Root 404 Metadata Title</title>`)
	require.Contains(
		t,
		report.RootMissing.Body,
		`<meta data-metagen-managed="true" name="description" content="Root 404 metadata description">`,
	)
	require.Contains(
		t,
		report.RootMissing.Body,
		`<meta data-metagen-managed="true" name="robots" content="noindex, nofollow">`,
	)
	require.Contains(
		t,
		report.RootMissing.Body,
		`<meta data-metagen-managed="true" property="og:title" content="Root 404 Metadata Title">`,
	)

	require.Equal(t, 404, report.DocsSibling.Status)
	require.Contains(t, report.DocsSibling.Body, `id="root-not-found"`)

	for _, tc := range []struct {
		path     string
		response responseSnapshot
	}{
		{"/docs/fail", report.DocsMissing},
		{"/docs/guide/missing", report.DocsUnmatched},
	} {
		t.Run(tc.path, func(t *testing.T) {
			body := tc.response.Body
			require.Equal(t, 404, tc.response.Status)
			require.Contains(t, body, `data-layout="docs"`)
			require.Contains(t, body, `id="docs-not-found"`)
			require.Contains(t, body, "Docs missing "+tc.path)
			require.Contains(t, body, `<title data-metagen-managed="true">Docs 404 Metadata Title</title>`)
			require.Contains(t, body, `<meta data-metagen-managed="true" name="description" content="Docs layout metadata">`)
			require.Equal(t, 1, strings.Count(body, `<title data-metagen-managed="true">`))
		})
	}
}
