package parts

import (
	"net/http"
	"path"

	"example.com/no-js-e2e/catchallapp/web/view"
	"github.com/RevoTale/no-js/v2/framework"
	"github.com/RevoTale/no-js/v2/framework/discovery"
)

func Feed(_ framework.RuntimeContext[*view.Context], r *http.Request) (discovery.FeedDocument, error) {
	page := path.Dir(path.Clean(r.URL.Path))
	return discovery.FeedDocument{
		Title:       "Updates for " + page,
		Link:        "https://example.com" + page,
		Description: "Documentation updates",
	}, nil
}
