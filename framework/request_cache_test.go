package framework

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCachedCall_DeduplicatesConcurrentCalls(t *testing.T) {
	t.Parallel()

	ctx := WithRequestCache(context.Background())
	release := make(chan struct{})
	started := make(chan struct{})
	var startedOnce sync.Once

	callCount := 0
	var mu sync.Mutex
	fn := func(context.Context) (string, error) {
		mu.Lock()
		callCount++
		mu.Unlock()
		startedOnce.Do(func() { close(started) })
		<-release
		return "ok", nil
	}

	resultCh := make(chan string, 2)
	errCh := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			value, err := CachedCall(ctx, "dedupe-key", fn)
			if err != nil {
				errCh <- err
				return
			}
			resultCh <- value
		}()
	}

	select {
	case <-started:
	case <-time.After(time.Second):
		require.FailNow(t, "cached call did not start")
	}

	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	assert.Equal(t, 1, callCount)
	mu.Unlock()

	close(release)

	for i := 0; i < 2; i++ {
		select {
		case err := <-errCh:
			require.NoError(t, err)
		case value := <-resultCh:
			assert.Equal(t, "ok", value)
		case <-time.After(time.Second):
			require.FailNow(t, "timed out waiting for cached call result")
		}
	}
}

func TestCachedCall_SharesNilInterfaceResults(t *testing.T) {
	t.Parallel()

	ctx := WithRequestCache(t.Context())
	calls := 0
	load := func(context.Context) (io.Reader, error) {
		calls++
		return nil, nil
	}
	for range 2 {
		reader, err := CachedCall(ctx, "avatar", load)
		require.NoError(t, err)
		require.True(t, reader == nil, "expected a nil interface, got %T", reader)
	}
	require.Equal(t, 1, calls)

	_, err := CachedCall(ctx, "avatar", func(context.Context) (any, error) {
		t.Fatal("a reused key must not run a second loader")
		return nil, nil
	})
	require.ErrorContains(t, err, "type mismatch")
}

func TestCachedCall_PreservesConcreteTypes(t *testing.T) {
	t.Parallel()

	for _, buffer := range []*bytes.Buffer{bytes.NewBufferString("avatar"), nil} {
		ctx := WithRequestCache(t.Context())
		_, err := CachedCall(ctx, "avatar", func(context.Context) (*bytes.Buffer, error) {
			return buffer, nil
		})
		require.NoError(t, err)
		reader, err := CachedCall(ctx, "avatar", func(context.Context) (io.Reader, error) {
			t.Fatal("a compatible interface must reuse the cached value")
			return nil, nil
		})
		require.NoError(t, err)
		require.Same(t, buffer, reader)
	}
}

func TestCachedCall_SharesLoaderError(t *testing.T) {
	t.Parallel()

	ctx := WithRequestCache(t.Context())
	want := errors.New("unavailable")
	calls := 0
	for range 2 {
		value, err := CachedCall(ctx, "avatar", func(context.Context) (any, error) {
			calls++
			return "partial", want
		})
		require.ErrorIs(t, err, want)
		require.Nil(t, value)
	}
	require.Equal(t, 1, calls)
}

func TestCachedCall_WithoutRequestCacheExecutesEveryTime(t *testing.T) {
	t.Parallel()

	callCount := 0
	fn := func(context.Context) (int, error) {
		callCount++
		return callCount, nil
	}

	first, err := CachedCall(context.Background(), "same-key", fn)
	require.NoError(t, err)
	second, err := CachedCall(context.Background(), "same-key", fn)
	require.NoError(t, err)

	assert.Equal(t, 1, first)
	assert.Equal(t, 2, second)
}
