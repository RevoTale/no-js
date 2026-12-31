package framework

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	frameworki18n "github.com/RevoTale/no-js/v2/framework/i18n"
	"github.com/RevoTale/no-js/v2/framework/metagen"
	"github.com/a-h/templ"
	"github.com/stretchr/testify/require"
)

type testPageRuntime struct {
	partial         bool
	notFoundContext NotFoundContext
	rendered        bool
}

func (runtime *testPageRuntime) AppContext() struct{} { return struct{}{} }
func (runtime *testPageRuntime) I18n() *frameworki18n.Resolver {
	return nil
}
func (runtime *testPageRuntime) ResolveRoot(*http.Request) *url.URL  { return nil }
func (runtime *testPageRuntime) IsPartialRequest(*http.Request) bool { return runtime.partial }
func (runtime *testPageRuntime) RenderPage(
	_ *http.Request,
	_ http.ResponseWriter,
	_ templ.Component,
	_ metagen.Metadata,
) error {
	runtime.rendered = true
	return nil
}
func (runtime *testPageRuntime) RespondNotFound(_ http.ResponseWriter, _ *http.Request, notFound NotFoundContext) {
	runtime.notFoundContext = notFound
}
func (runtime *testPageRuntime) RespondServerError(http.ResponseWriter, *http.Request, error) {}
func (runtime *testPageRuntime) LogServerError(error)                                         {}
func (runtime *testPageRuntime) LogResolverTiming(ResolverTiming)                             {}

func exactEmptyParams(pattern string) ParamsParser[EmptyParams] {
	return func(requestPath string) (EmptyParams, bool) {
		return EmptyParams{}, requestPath == pattern
	}
}

func TestPageOnlyRouteHandlerKeepsInternalRouteIDOnNotFound(t *testing.T) {
	runtime := &testPageRuntime{}
	handler := PageOnlyRouteHandler[struct{}, EmptyParams, struct{}]{
		Page: PageModule[struct{}, EmptyParams, struct{}]{
			RouteID:     "_group__marketing/about",
			Pattern:     "/about",
			ParseParams: exactEmptyParams("/about"),
			Load: func(context.Context, struct{}, *http.Request, EmptyParams) (struct{}, error) {
				return struct{}{}, ErrNotFound
			},
			Render: func(struct{}) templ.Component {
				return templ.ComponentFunc(func(context.Context, io.Writer) error { return nil })
			},
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/about", nil)
	rec := httptest.NewRecorder()

	ok := handler.TryServe(runtime, rec, req)
	require.True(t, ok)
	require.Equal(t, "_group__marketing/about", runtime.notFoundContext.MatchedRouteID)
	require.Equal(t, "/about", runtime.notFoundContext.MatchedRoutePattern)
}

func TestMetadataChainCancellation(t *testing.T) {
	t.Parallel()

	missing := fmt.Errorf("article: %w", ErrNotFound)
	failed := errors.New("catalog unavailable")
	canceled := fmt.Errorf("lookup: %w", context.Canceled)
	joined := fmt.Errorf("navigation: %w", errors.Join(failed, context.Canceled))
	for _, tc := range []struct {
		name          string
		pageErr       error
		layoutErr     error
		cancelRequest bool
		want          error
	}{
		{name: "not found", pageErr: missing, want: missing},
		{name: "server error", pageErr: failed, want: failed},
		{name: "independent layout error", pageErr: missing, layoutErr: failed, want: failed},
		{name: "joined layout error", pageErr: missing, layoutErr: joined, want: failed},
		{name: "independent deadline", pageErr: missing, layoutErr: context.DeadlineExceeded, want: context.DeadlineExceeded},
		{name: "page canceled its own lookup", pageErr: canceled, want: canceled},
		{name: "request canceled", cancelRequest: true, want: context.Canceled},
	} {
		for _, api := range []string{"MetaGenContextChain", "MetaGenChain"} {
			t.Run(api+"/"+tc.name, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
				defer cancel()
				if tc.cancelRequest {
					cancel()
				}
				layout := func(ctx context.Context) (metagen.Metadata, error) {
					<-ctx.Done()
					if tc.layoutErr != nil {
						return metagen.Metadata{}, tc.layoutErr
					}
					return metagen.Metadata{}, fmt.Errorf("navigation: %w", ctx.Err())
				}

				var page PageModule[struct{}, EmptyParams, struct{}]
				if api == "MetaGenContextChain" {
					page.MetaGenContextChain = []PageMetaGenContext[struct{}, EmptyParams]{
						func(meta MetaContext[struct{}], _ EmptyParams) (metagen.Metadata, error) {
							return layout(meta.Context())
						},
						func(MetaContext[struct{}], EmptyParams) (metagen.Metadata, error) {
							return metagen.Metadata{}, tc.pageErr
						},
					}
				} else {
					page.MetaGenChain = []PageMetaGen[struct{}, EmptyParams]{
						func(ctx context.Context, _ struct{}, _ *http.Request, _ EmptyParams) (metagen.Metadata, error) {
							return layout(ctx)
						},
						func(context.Context, struct{}, *http.Request, EmptyParams) (metagen.Metadata, error) {
							return metagen.Metadata{}, tc.pageErr
						},
					}
				}

				req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/docs", nil)
				_, err := resolveMetadata(&testPageRuntime{}, ctx, struct{}{}, req, EmptyParams{}, page)
				require.ErrorIs(t, err, tc.want)
				if !tc.cancelRequest {
					require.NoError(t, ctx.Err())
				}
			})
		}
	}
}

func TestPageOnlyRouteHandlerPassesPartialFlagToCompose(t *testing.T) {
	runtime := &testPageRuntime{partial: true}
	called := false
	handler := PageOnlyRouteHandler[struct{}, EmptyParams, struct{}]{
		Page: PageModule[struct{}, EmptyParams, struct{}]{
			RouteID:     "dashboard",
			Pattern:     "/dashboard",
			ParseParams: exactEmptyParams("/dashboard"),
			Load: func(context.Context, struct{}, *http.Request, EmptyParams) (struct{}, error) {
				return struct{}{}, nil
			},
			Compose: func(
				_ context.Context,
				_ RuntimeContext[struct{}],
				_ *http.Request,
				_ metagen.Metadata,
				_ struct{},
				_ EmptyParams,
				partial bool,
			) (templ.Component, error) {
				called = true
				require.True(t, partial)
				return templ.ComponentFunc(func(context.Context, io.Writer) error { return nil }), nil
			},
			Render: func(struct{}) templ.Component {
				t.Fatal("Render should not be used when Compose is present")
				return nil
			},
			RootLayout: func(metagen.Metadata, string, templ.Component) templ.Component {
				t.Fatal("RootLayout should not be used for partial requests")
				return nil
			},
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	rec := httptest.NewRecorder()

	ok := handler.TryServe(runtime, rec, req)
	require.True(t, ok)
	require.True(t, called)
	require.True(t, runtime.rendered)
}
