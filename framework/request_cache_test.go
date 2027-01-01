package framework

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCachedCall_DeduplicatesConcurrentCalls(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx := WithRequestCache(t.Context())
		release := make(chan struct{})
		var calls atomic.Int32
		load := func(context.Context) (string, error) {
			calls.Add(1)
			<-release
			return "ok", nil
		}

		type result struct {
			value string
			err   error
		}
		var readers [2]result
		for i := range readers {
			go func() {
				readers[i].value, readers[i].err = CachedCall(ctx, "dedupe-key", load)
			}()
		}
		synctest.Wait()

		waiterCtx, cancel := context.WithCancel(ctx)
		var waiter result
		go func() {
			waiter.value, waiter.err = CachedCall(waiterCtx, "dedupe-key", load)
		}()
		synctest.Wait()
		assert.Zero(t, waiter)
		cancel()
		synctest.Wait()

		assert.ErrorIs(t, waiter.err, context.Canceled)
		assert.Empty(t, waiter.value)
		assert.Zero(t, readers)
		assert.Equal(t, int32(1), calls.Load())

		close(release)
		synctest.Wait()
		for _, reader := range readers {
			assert.NoError(t, reader.err)
			assert.Equal(t, "ok", reader.value)
		}
		value, err := CachedCall(ctx, "dedupe-key", load)
		require.NoError(t, err)
		assert.Equal(t, "ok", value)
		assert.Equal(t, int32(1), calls.Load())
	})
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
