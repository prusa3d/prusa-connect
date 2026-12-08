// Package photos fetches the catalogue's photos of materials once and keeps
// them in a folder of the module's data directory, so a page shows a photo
// from this server and no browser reaches the catalogue's host.
package photos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// MaxBytes is the largest photo kept. A module route answers at most 1 MiB,
// and the head of the answer needs room beside the body. A larger photo is
// shrunk to fit.
const MaxBytes = 1<<20 - 64<<10

// fetchTimeout bounds one download of one photo.
const fetchTimeout = 30 * time.Second

// tempPattern names a photo being written. New removes what a crash left.
const tempPattern = "photo-*.tmp"

// The ways a photo is refused.
var (
	// ErrRefused reports an address that is not https on the host the cache
	// was made for.
	ErrRefused = errors.New("photos: the address is not on the catalogue's host")
	// ErrTooLarge reports a download over DownloadMax, or a photo that stays
	// over MaxBytes once shrunk.
	ErrTooLarge = errors.New("photos: the photo is too large")
	// ErrNotImage reports an answer that is not a PNG, JPEG, WebP or GIF image.
	ErrNotImage = errors.New("photos: the answer is not an image")
)

// Photo is one picture and its media type, read from its bytes.
type Photo struct {
	Body        []byte
	ContentType string
}

// Cache answers a photo from its folder, or downloads it once. Two callers
// asking for the same address at once share one download.
type Cache struct {
	dir    string
	host   string
	client *http.Client

	mu     sync.Mutex
	flight map[string]*call
}

type call struct {
	done  chan struct{}
	photo Photo
	err   error
}

// New makes a cache that keeps photos in dir and fetches them from host
// alone, over https. A nil client takes one with a timeout per photo.
func New(dir, host string, client *http.Client) (*Cache, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("make the photo folder: %w", err)
	}

	sweep(dir)

	if client == nil {
		client = &http.Client{Timeout: fetchTimeout}
	}

	// A redirect stays on https and on the host, so no answer leads the
	// module to an address the operator did not approve.
	guarded := *client
	guarded.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || req.URL.Scheme != "https" || req.URL.Hostname() != host {
			return ErrRefused
		}

		return nil
	}

	return &Cache{dir: dir, host: host, client: &guarded, flight: map[string]*call{}}, nil
}

// sweep removes the files a crash left half written.
func sweep(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	for _, e := range entries {
		if ok, _ := filepath.Match(tempPattern, e.Name()); ok && !e.IsDir() {
			_ = os.Remove(filepath.Join(dir, e.Name())) // a leftover; the next fetch writes it again
		}
	}
}

// Get answers the photo at rawURL, from the folder when it was fetched before.
func (c *Cache) Get(ctx context.Context, rawURL string) (Photo, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Hostname() != c.host || u.User != nil {
		return Photo{}, ErrRefused
	}

	path := filepath.Join(c.dir, key(rawURL))

	if body, readErr := os.ReadFile(path); readErr == nil {
		return read(body)
	}

	c.mu.Lock()
	if running, ok := c.flight[rawURL]; ok {
		c.mu.Unlock()

		select {
		case <-running.done:
			return running.photo, running.err
		case <-ctx.Done():
			return Photo{}, fmt.Errorf("wait for the photo: %w", ctx.Err())
		}
	}

	running := &call{done: make(chan struct{})}
	c.flight[rawURL] = running
	c.mu.Unlock()

	running.photo, running.err = c.fetch(ctx, rawURL, path)

	c.mu.Lock()
	delete(c.flight, rawURL)
	c.mu.Unlock()
	close(running.done)

	return running.photo, running.err
}

// key is the file name of a photo: the hash of its address, so an address
// never names a path.
func key(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))

	return hex.EncodeToString(sum[:16]) + ".img"
}

func (c *Cache) fetch(ctx context.Context, rawURL, path string) (Photo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Photo{}, fmt.Errorf("ask for the photo: %w", err)
	}

	req.Header.Set("Accept", "image/png, image/jpeg, image/webp, image/gif")

	resp, err := c.client.Do(req)
	if err != nil {
		return Photo{}, fmt.Errorf("fetch the photo: %w", err)
	}

	defer func() { _ = resp.Body.Close() }() // the body was read whole or is abandoned

	if resp.StatusCode != http.StatusOK {
		return Photo{}, fmt.Errorf("fetch the photo: the host answered %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, DownloadMax+1))
	if err != nil {
		return Photo{}, fmt.Errorf("read the photo: %w", err)
	}

	if len(body) > DownloadMax {
		return Photo{}, ErrTooLarge
	}

	photo, err := read(body)
	if err != nil {
		return Photo{}, err
	}

	// A photo a route cannot carry is kept as a smaller JPEG.
	if len(body) > MaxBytes {
		if body, err = shrink(body); err != nil {
			return Photo{}, err
		}

		photo = Photo{Body: body, ContentType: "image/jpeg"}
	}

	if err = keep(path, body); err != nil {
		return Photo{}, err
	}

	return photo, nil
}

// read checks the bytes are an image of a kind a browser draws, by their
// content rather than by what the host said.
func read(body []byte) (Photo, error) {
	kind := http.DetectContentType(body)
	switch kind {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
		return Photo{Body: body, ContentType: kind}, nil
	default:
		media, _, _ := strings.Cut(kind, ";")

		return Photo{}, fmt.Errorf("%w: %s", ErrNotImage, media)
	}
}

// keep writes the photo beside its final name, then renames it, so a reader
// never meets half a photo.
func keep(path string, body []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), tempPattern)
	if err != nil {
		return fmt.Errorf("keep the photo: %w", err)
	}

	_, err = tmp.Write(body)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}

	if err != nil {
		_ = os.Remove(tmp.Name()) // the half-written file; the error below is the one that counts

		return fmt.Errorf("keep the photo: %w", err)
	}

	return nil
}
