package spotify

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // register decoders
	_ "image/png"
	"io"
	"net/http"
	"sync"
	"time"

	_ "golang.org/x/image/webp"
)

const (
	imageCacheSize = 256
	maxImageBytes  = 16 << 20
	imageTimeout   = 30 * time.Second
)

// lru is a small non-thread-safe LRU map; callers hold their own lock.
type lru[K comparable, V any] struct {
	cap int
	ll  *list.List
	m   map[K]*list.Element
}

type lruEntry[K comparable, V any] struct {
	key K
	val V
}

func newLRU[K comparable, V any](capacity int) *lru[K, V] {
	return &lru[K, V]{cap: capacity, ll: list.New(), m: make(map[K]*list.Element)}
}

func (c *lru[K, V]) get(k K) (V, bool) {
	if e, ok := c.m[k]; ok {
		c.ll.MoveToFront(e)
		return e.Value.(*lruEntry[K, V]).val, true
	}
	var zero V
	return zero, false
}

func (c *lru[K, V]) add(k K, v V) {
	if e, ok := c.m[k]; ok {
		e.Value.(*lruEntry[K, V]).val = v
		c.ll.MoveToFront(e)
		return
	}
	c.m[k] = c.ll.PushFront(&lruEntry[K, V]{k, v})
	for c.ll.Len() > c.cap {
		last := c.ll.Back()
		c.ll.Remove(last)
		delete(c.m, last.Value.(*lruEntry[K, V]).key)
	}
}

func (c *lru[K, V]) len() int { return c.ll.Len() }

// imageCache is an LRU of decoded images with de-duplicated loads.
type imageCache struct {
	mu       sync.Mutex
	cache    *lru[string, image.Image]
	inflight map[string]*imageCall
}

type imageCall struct {
	done chan struct{}
	img  image.Image
	err  error
}

func newImageCache(n int) *imageCache {
	return &imageCache{cache: newLRU[string, image.Image](n), inflight: map[string]*imageCall{}}
}

// get returns the cached image or loads it once with fetch, whatever the
// number of concurrent callers. The load is not tied to any one caller's
// ctx, so a cancelled caller does not fail the others.
func (ic *imageCache) get(ctx context.Context, url string, fetch func(context.Context, string) (image.Image, error)) (image.Image, error) {
	ic.mu.Lock()
	if img, ok := ic.cache.get(url); ok {
		ic.mu.Unlock()
		return img, nil
	}
	call, ok := ic.inflight[url]
	if !ok {
		call = &imageCall{done: make(chan struct{})}
		ic.inflight[url] = call
		go func() {
			lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), imageTimeout)
			defer cancel()
			call.img, call.err = fetch(lctx, url)
			ic.mu.Lock()
			delete(ic.inflight, url)
			if call.err == nil {
				ic.cache.add(url, call.img)
			}
			ic.mu.Unlock()
			close(call.done)
		}()
	}
	ic.mu.Unlock()
	select {
	case <-call.done:
		return call.img, call.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Image downloads and decodes a JPEG/PNG image (cached in memory, LRU 256).
func (c *Client) Image(ctx context.Context, url string) (image.Image, error) {
	if url == "" {
		return nil, errors.New("spotify: empty image URL")
	}
	return c.images.get(ctx, url, c.fetchImage)
}

func (c *Client) fetchImage(ctx context.Context, url string) (image.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// Image CDNs need no auth; never send the bearer token there.
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "image/jpeg, image/png, image/webp, image/*;q=0.8")
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("spotify: image: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, &APIError{Status: resp.StatusCode, Message: "spotify: image: " + http.StatusText(resp.StatusCode)}
	}
	img, _, err := image.Decode(io.LimitReader(resp.Body, maxImageBytes))
	if err != nil {
		return nil, fmt.Errorf("spotify: decode image: %w", err)
	}
	return img, nil
}
