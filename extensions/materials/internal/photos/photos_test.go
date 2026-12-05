package photos

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 250, G: 100, B: 50, A: 255})

	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

// serve answers path with body, counting the requests.
func serve(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *Cache, *atomic.Int32) {
	t.Helper()

	var hits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		handler(w, r)
	}))
	t.Cleanup(server.Close)

	u, _ := url.Parse(server.URL)

	cache, err := New(t.TempDir(), u.Hostname(), server.Client())
	if err != nil {
		t.Fatal(err)
	}

	return server, cache, &hits
}

func TestAPhotoIsFetchedOnceAndKept(t *testing.T) {
	t.Parallel()

	body := pngBytes(t)
	server, cache, hits := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) })

	for range 3 {
		photo, err := cache.Get(context.Background(), server.URL+"/p/a.png")
		if err != nil {
			t.Fatal(err)
		}

		if photo.ContentType != "image/png" || !bytes.Equal(photo.Body, body) {
			t.Fatalf("got %s, %d bytes", photo.ContentType, len(photo.Body))
		}
	}

	if hits.Load() != 1 {
		t.Errorf("the host was asked %d times, want once", hits.Load())
	}

	server.Close()

	if _, err := cache.Get(context.Background(), server.URL+"/p/a.png"); err != nil {
		t.Errorf("a kept photo needs the host: %v", err)
	}
}

func TestCallersAtOnceShareOneDownload(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	body := pngBytes(t)
	server, cache, hits := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		<-release
		_, _ = w.Write(body)
	})

	var wg sync.WaitGroup

	errs := make(chan error, 5)

	for range 5 {
		wg.Go(func() {
			_, err := cache.Get(context.Background(), server.URL+"/shared.png")
			errs <- err
		})
	}

	close(release)
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}

	if hits.Load() != 1 {
		t.Errorf("the host was asked %d times, want once", hits.Load())
	}
}

func TestAPhotoIsRefused(t *testing.T) {
	t.Parallel()

	body := pngBytes(t)
	server, cache, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/html":
			_, _ = w.Write([]byte("<html><body>not a picture</body></html>"))
		case "/big":
			_, _ = w.Write(append(body, make([]byte, DownloadMax)...))
		case "/away":
			http.Redirect(w, r, "https://elsewhere.example/a.png", http.StatusFound)
		case "/gone":
			http.NotFound(w, r)
		}
	})

	for _, c := range []struct {
		address string
		want    error
	}{
		{server.URL + "/html", ErrNotImage},
		{server.URL + "/big", ErrTooLarge},
		{server.URL + "/away", ErrRefused},
		{strings.Replace(server.URL, "https://", "http://", 1) + "/a.png", ErrRefused},
		{"https://elsewhere.example/a.png", ErrRefused},
		{server.URL + "/gone", nil},
	} {
		_, err := cache.Get(context.Background(), c.address)
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: got %v, want %v", c.address, err, c.want)
		}
	}

	entries, _ := os.ReadDir(cache.dir)
	if len(entries) != 0 {
		t.Errorf("a refused photo left %d files", len(entries))
	}
}

func TestNewRemovesHalfWrittenPhotos(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	left := filepath.Join(dir, "photo-123.tmp")

	if err := os.WriteFile(left, []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := New(dir, "files.openprinttag.org", nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(left); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the leftover is still there: %v", err)
	}
}

// noisyPNG is a PNG of noise, which compresses badly, so it is larger than a
// route carries.
func noisyPNG(t *testing.T, side int) []byte {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	seed := uint32(1)

	for i := range img.Pix {
		seed = seed*1664525 + 1013904223
		img.Pix[i] = byte(seed >> 24)
	}

	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

func TestALargePhotoIsShrunk(t *testing.T) {
	t.Parallel()

	body := noisyPNG(t, 1200)
	if len(body) <= MaxBytes {
		t.Fatalf("the test photo is %d bytes, want over %d", len(body), MaxBytes)
	}

	server, cache, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	})

	photo, err := cache.Get(context.Background(), server.URL+"/large.png")
	if err != nil {
		t.Fatal(err)
	}

	if photo.ContentType != "image/jpeg" || len(photo.Body) > MaxBytes {
		t.Fatalf("got %s of %d bytes", photo.ContentType, len(photo.Body))
	}

	config, _, err := image.DecodeConfig(bytes.NewReader(photo.Body))
	if err != nil || max(config.Width, config.Height) > previewSide {
		t.Fatalf("the shrunk photo is %d × %d (%v)", config.Width, config.Height, err)
	}

	// The kept copy is the shrunk one.
	again, err := cache.Get(context.Background(), server.URL+"/large.png")
	if err != nil || !bytes.Equal(again.Body, photo.Body) {
		t.Fatalf("the second read differs: %v", err)
	}
}

func TestAPhotoClaimingTooManyPixelsIsRefused(t *testing.T) {
	t.Parallel()

	// A PNG whose header claims 100 000 × 100 000 pixels, padded past
	// MaxBytes so the cache tries to shrink it.
	header := []byte{0, 1, 0x86, 0xa0, 0, 1, 0x86, 0xa0, 8, 6, 0, 0, 0}
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	_ = binary.Write(&b, binary.BigEndian, uint32(len(header)))
	chunk := append([]byte("IHDR"), header...)
	b.Write(chunk)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	b.Write(make([]byte, MaxBytes))

	server, cache, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(b.Bytes())
	})

	if _, err := cache.Get(context.Background(), server.URL+"/bomb.png"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v, want ErrTooLarge", err)
	}
}
