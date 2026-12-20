package appstore

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
)

// DownloadProgress reports CDN download progress and transfer speed.
type DownloadProgress struct {
	Downloaded int64
	Total      int64
	BytesPerS  float64
}

// DownloadOptions configures concurrent CDN IPA download.
type DownloadOptions struct {
	Threads    int
	MaxBytes   int64
	HTTPClient *http.Client
	OnProgress func(DownloadProgress)
	// Resume preserves completed/partial chunk files on interruption and resumes from existing bytes
	// when the remote Content-Length and ETag still match.
	Resume bool
	// ExpectedMD5 optionally verifies the hex-encoded MD5 digest of the downloaded IPA before finalizing.
	ExpectedMD5 string
	// AllowInsecureHTTP permits http:// URLs in unit tests only.
	AllowInsecureHTTP bool
}

const (
	defaultDownloadThreads = 8
	chunkRetryCount        = 3
	chunkRetryDelay        = 2 * time.Second
)

type resumeManifest struct {
	URL     string `json:"url"`
	Total   int64  `json:"total"`
	ETag    string `json:"etag,omitempty"`
	Threads int    `json:"threads"`
}

// ValidateDownloadURL enforces HTTPS and *.apple.com host restriction on the initial CDN URL.
func ValidateDownloadURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return errors.New("appstore: invalid download URL")
	}
	if u.Scheme != "https" {
		return errors.New("appstore: download URL must use HTTPS")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || !strings.HasSuffix(host, ".apple.com") {
		return errors.New("appstore: download URL must be from an Apple domain (*.apple.com)")
	}
	return nil
}

// DownloadFile downloads an IPA from rawURL to destPath using parallel HTTP Range requests when supported,
// falling back to single-stream download otherwise. Writes atomically via temporary files.
func DownloadFile(ctx context.Context, rawURL, destPath string, opts DownloadOptions) error {
	if !opts.AllowInsecureHTTP {
		if err := ValidateDownloadURL(rawURL); err != nil {
			return err
		}
	}
	threads := opts.Threads
	if threads <= 0 {
		threads = defaultDownloadThreads
	} else if threads > 32 {
		threads = 32
	}

	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Minute}
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}

	supportsRange, contentLength, etag := probeRange(ctx, client, rawURL)
	if opts.MaxBytes > 0 && contentLength > opts.MaxBytes {
		return fmt.Errorf("appstore: file too large (%d bytes exceeds %d byte limit)", contentLength, opts.MaxBytes)
	}

	expectedMD5 := strings.TrimSpace(opts.ExpectedMD5)
	if !supportsRange || threads <= 1 || contentLength < 1<<20 {
		return downloadSingleStream(ctx, client, rawURL, destPath, opts.MaxBytes, expectedMD5, opts.OnProgress)
	}

	return downloadChunked(ctx, client, rawURL, destPath, contentLength, etag, threads, opts.Resume, expectedMD5, opts.OnProgress)
}

func probeRange(ctx context.Context, client *http.Client, rawURL string) (bool, int64, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		return false, 0, ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, 0, ""
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, 0, ""
	}
	if !strings.EqualFold(resp.Header.Get("Accept-Ranges"), "bytes") {
		return false, 0, ""
	}
	cl, err := strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
	if err != nil || cl <= 0 {
		return false, 0, ""
	}
	return true, cl, strings.TrimSpace(resp.Header.Get("ETag"))
}

func downloadSingleStream(ctx context.Context, client *http.Client, rawURL, destPath string, maxBytes int64, expectedMD5 string, onProgress func(DownloadProgress)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("appstore: CDN HTTP %d", resp.StatusCode)
	}
	total := resp.ContentLength
	if maxBytes > 0 && total > maxBytes {
		return fmt.Errorf("appstore: file too large (%d bytes exceeds %d byte limit)", total, maxBytes)
	}

	tmp := destPath + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()

	var md5Hash io.Writer
	var sumFn func() string
	if expectedMD5 != "" {
		h := md5.New()
		md5Hash = h
		sumFn = func() string { return hex.EncodeToString(h.Sum(nil)) }
	}

	var downloaded int64
	lastTick := time.Now()
	var lastBytes int64
	buf := make([]byte, 128*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			downloaded += int64(n)
			if maxBytes > 0 && downloaded > maxBytes {
				return errors.New("appstore: download exceeded maximum size")
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			if md5Hash != nil {
				_, _ = md5Hash.Write(buf[:n])
			}
			if onProgress != nil && time.Since(lastTick) >= 250*time.Millisecond {
				elapsed := time.Since(lastTick).Seconds()
				speed := float64(downloaded-lastBytes) / elapsed
				lastTick = time.Now()
				lastBytes = downloaded
				onProgress(DownloadProgress{Downloaded: downloaded, Total: total, BytesPerS: speed})
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if sumFn != nil {
		if gotMD5 := sumFn(); !strings.EqualFold(gotMD5, expectedMD5) {
			return fmt.Errorf("appstore: download MD5 mismatch: got %s, want %s", gotMD5, expectedMD5)
		}
	}
	if onProgress != nil {
		onProgress(DownloadProgress{Downloaded: downloaded, Total: total})
	}
	if err := os.Rename(tmp, destPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

type chunkSpec struct {
	index int
	start int64
	end   int64
}

func downloadChunked(ctx context.Context, client *http.Client, rawURL, destPath string, total int64, etag string, threads int, resume bool, expectedMD5 string, onProgress func(DownloadProgress)) error {
	chunkSize := (total + int64(threads) - 1) / int64(threads)
	var chunks []chunkSpec
	for i := range threads {
		start := int64(i) * chunkSize
		if start >= total {
			break
		}
		end := start + chunkSize - 1
		if end >= total {
			end = total - 1
		}
		chunks = append(chunks, chunkSpec{index: i, start: start, end: end})
	}

	partPaths := make([]string, len(chunks))
	for i := range chunks {
		partPaths[i] = fmt.Sprintf("%s.part%d", destPath, i)
	}
	manifestPath := destPath + ".resume.json"
	cleanupParts := func() {
		for _, p := range partPaths {
			_ = os.Remove(p)
		}
		_ = os.Remove(manifestPath)
	}

	wantManifest := resumeManifest{
		URL:     rawURL,
		Total:   total,
		ETag:    etag,
		Threads: len(chunks),
	}
	if resume {
		if !resumeManifestMatches(manifestPath, wantManifest) {
			cleanupParts()
			_ = writeResumeManifest(manifestPath, wantManifest)
		}
	} else {
		cleanupParts()
	}

	chunkCounts := make([]atomic.Int64, len(chunks))
	if resume {
		for i, ch := range chunks {
			expected := ch.end - ch.start + 1
			if st, err := os.Stat(partPaths[i]); err == nil && !st.IsDir() {
				if st.Size() > expected {
					_ = os.Remove(partPaths[i])
				} else if st.Size() > 0 {
					chunkCounts[i].Store(st.Size())
				}
			}
		}
	}

	stopProgress := make(chan struct{})
	var progressWG sync.WaitGroup
	if onProgress != nil {
		progressWG.Add(1)
		go func() {
			defer progressWG.Done()
			ticker := time.NewTicker(250 * time.Millisecond)
			defer ticker.Stop()
			lastTick := time.Now()
			var lastBytes int64
			for i := range chunkCounts {
				lastBytes += chunkCounts[i].Load()
			}
			for {
				select {
				case <-stopProgress:
					return
				case <-ticker.C:
					var sum int64
					for i := range chunkCounts {
						sum += chunkCounts[i].Load()
					}
					elapsed := time.Since(lastTick).Seconds()
					speed := 0.0
					if elapsed > 0 && sum >= lastBytes {
						speed = float64(sum-lastBytes) / elapsed
					}
					lastTick = time.Now()
					lastBytes = sum
					onProgress(DownloadProgress{Downloaded: sum, Total: total, BytesPerS: speed})
				}
			}
		}()
	}

	g, gctx := errgroup.WithContext(ctx)
	for _, ch := range chunks {
		ch := ch
		g.Go(func() error {
			return downloadOneChunk(gctx, client, rawURL, partPaths[ch.index], ch, &chunkCounts[ch.index])
		})
	}
	err := g.Wait()
	close(stopProgress)
	progressWG.Wait()
	if err != nil {
		if !resume {
			cleanupParts()
		}
		return err
	}

	tmpOut := destPath + ".merging"
	out, err := os.Create(tmpOut)
	if err != nil {
		if !resume {
			cleanupParts()
		}
		return err
	}
	var mergeWriter io.Writer = out
	var sumFn func() string
	if expectedMD5 != "" {
		h := md5.New()
		mergeWriter = io.MultiWriter(out, h)
		sumFn = func() string { return hex.EncodeToString(h.Sum(nil)) }
	}
	for _, p := range partPaths {
		in, openErr := os.Open(p)
		if openErr != nil {
			_ = out.Close()
			_ = os.Remove(tmpOut)
			if !resume {
				cleanupParts()
			}
			return openErr
		}
		_, copyErr := io.Copy(mergeWriter, in)
		_ = in.Close()
		if copyErr != nil {
			_ = out.Close()
			_ = os.Remove(tmpOut)
			if !resume {
				cleanupParts()
			}
			return copyErr
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmpOut)
		if !resume {
			cleanupParts()
		}
		return err
	}
	if sumFn != nil {
		if gotMD5 := sumFn(); !strings.EqualFold(gotMD5, expectedMD5) {
			_ = os.Remove(tmpOut)
			// Always purge corrupted chunks so a subsequent retry fetches clean data.
			cleanupParts()
			return fmt.Errorf("appstore: download MD5 mismatch: got %s, want %s", gotMD5, expectedMD5)
		}
	}
	cleanupParts()
	if err := os.Rename(tmpOut, destPath); err != nil {
		_ = os.Remove(tmpOut)
		return err
	}
	if onProgress != nil {
		onProgress(DownloadProgress{Downloaded: total, Total: total})
	}
	return nil
}

func resumeManifestMatches(manifestPath string, want resumeManifest) bool {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return false
	}
	var got resumeManifest
	if err := json.Unmarshal(raw, &got); err != nil {
		return false
	}
	return got.URL == want.URL && got.Total == want.Total && got.ETag == want.ETag && got.Threads == want.Threads
}

func writeResumeManifest(manifestPath string, m resumeManifest) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return os.WriteFile(manifestPath, raw, 0o600)
}

func downloadOneChunk(ctx context.Context, client *http.Client, rawURL, partPath string, ch chunkSpec, counter *atomic.Int64) error {
	expected := ch.end - ch.start + 1
	var lastErr error
	for attempt := range chunkRetryCount {
		var existing int64
		if st, err := os.Stat(partPath); err == nil && !st.IsDir() {
			if st.Size() == expected {
				counter.Store(expected)
				return nil
			}
			if st.Size() > 0 && st.Size() < expected {
				existing = st.Size()
			} else if st.Size() > expected {
				_ = os.Remove(partPath)
			}
		}
		counter.Store(existing)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", ch.start+existing, ch.end))
		resp, err := client.Do(req)
		if err == nil {
			err = writeChunkResponse(resp, partPath, ch.start, existing, expected, counter)
		}
		if err == nil {
			return nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt < chunkRetryCount-1 {
			t := time.NewTimer(chunkRetryDelay)
			select {
			case <-ctx.Done():
				t.Stop()
				return ctx.Err()
			case <-t.C:
			}
		}
	}
	return fmt.Errorf("appstore: chunk %d failed: %w", ch.index, lastErr)
}

func parseContentRangeStart(header string) (int64, bool) {
	s := strings.TrimSpace(header)
	if !strings.HasPrefix(strings.ToLower(s), "bytes ") {
		return 0, false
	}
	rangePart := strings.TrimSpace(s[len("bytes "):])
	if slash := strings.IndexByte(rangePart, '/'); slash >= 0 {
		rangePart = rangePart[:slash]
	}
	dash := strings.IndexByte(rangePart, '-')
	if dash <= 0 {
		return 0, false
	}
	start, err := strconv.ParseInt(strings.TrimSpace(rangePart[:dash]), 10, 64)
	if err != nil || start < 0 {
		return 0, false
	}
	return start, true
}

func writeChunkResponse(resp *http.Response, partPath string, chunkStart, existing, expected int64, counter *atomic.Int64) error {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	// If the server ignored Range and returned 200 OK while we tried to resume mid-chunk,
	// restart this chunk cleanly from byte 0.
	if resp.StatusCode == http.StatusOK && existing > 0 {
		existing = 0
		counter.Store(0)
	} else if resp.StatusCode == http.StatusPartialContent && existing > 0 {
		cr := resp.Header.Get("Content-Range")
		gotStart, ok := parseContentRangeStart(cr)
		if !ok {
			return fmt.Errorf("invalid Content-Range %q for resume offset %d", cr, chunkStart+existing)
		}
		if gotStart == chunkStart {
			// Server restarted the chunk from its beginning despite resume Range header.
			existing = 0
			counter.Store(0)
		} else if gotStart != chunkStart+existing {
			return fmt.Errorf("unexpected Content-Range %q for resume offset %d", cr, chunkStart+existing)
		}
	}

	flags := os.O_CREATE | os.O_WRONLY
	if existing > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(partPath, flags, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	written := existing
	buf := make([]byte, 128*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > expected {
				return fmt.Errorf("chunk exceeded expected size (%d > %d)", written, expected)
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			counter.Store(written)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if written != expected {
		return fmt.Errorf("short chunk: got %d bytes, want %d", written, expected)
	}
	return f.Close()
}
