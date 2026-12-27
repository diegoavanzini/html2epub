package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/vincent-petithory/dataurl"
)

const userAgent = "Mozilla/5.0 (compatible; html2epub/1.0)"

// Fetch returns a resource referenced by the page, given as an absolute or data
// URL. Local files are only available to local pages.
func (p *Page) Fetch(ctx context.Context, address, accept string, limit int64) ([]byte, error) {
	if strings.HasPrefix(address, "data:") {
		decoded, err := dataurl.DecodeString(address)
		if err != nil {
			return nil, fmt.Errorf("decoding data URL: %w", err)
		}
		return decoded.Data, nil
	}

	u, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("parsing address: %w", err)
	}
	switch u.Scheme {
	case "http", "https":
		referer := ""
		if !p.Local {
			referer = p.URL.Scheme + "://" + p.URL.Host + "/"
		}
		data, _, _, err := download(ctx, p.client, address, accept, referer, limit)
		return data, err
	case "file":
		// A web page must never pull files from this computer into the book.
		if !p.Local {
			return nil, errors.New("local files cannot be referenced by a web page")
		}
		path := filePath(u)
		// Opening a foreign network share would send the user's credentials to it.
		volume := filepath.VolumeName(path)
		if strings.HasPrefix(volume, `\\`) && !strings.EqualFold(volume, filepath.VolumeName(filePath(p.URL))) {
			return nil, errors.New("network shares other than the page's one are not allowed")
		}
		return readFile(path, limit)
	default:
		return nil, fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
}

// download returns the body, its content type and the URL after redirects.
func download(ctx context.Context, client *http.Client, address, accept, referer string, limit int64) ([]byte, string, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", accept)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", nil, fmt.Errorf("downloading: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // nothing to recover after reading

	if resp.StatusCode != http.StatusOK {
		return nil, "", nil, fmt.Errorf("server returned %s", resp.Status)
	}
	data, err := readLimited(resp.Body, limit)
	if err != nil {
		return nil, "", nil, err
	}
	return data, resp.Header.Get("Content-Type"), resp.Request.URL, nil
}

func readFile(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("opening file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening file: %w", err)
	}
	defer func() { _ = f.Close() }() // read-only
	return readLimited(f, limit)
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("reading: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("larger than %d MB", limit>>20)
	}
	return data, nil
}

// fileURL converts an absolute path, including Windows drive and UNC paths.
func fileURL(path string) *url.URL {
	slashed := filepath.ToSlash(path)
	if rest, ok := strings.CutPrefix(slashed, "//"); ok {
		host, share, _ := strings.Cut(rest, "/")
		return &url.URL{Scheme: "file", Host: host, Path: "/" + share}
	}
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return &url.URL{Scheme: "file", Path: slashed}
}

// filePath is the inverse of fileURL.
func filePath(u *url.URL) string {
	path := u.Path
	if u.Host != "" && u.Host != "localhost" {
		path = "//" + u.Host + path
	} else if len(path) > 2 && path[0] == '/' && path[2] == ':' {
		path = path[1:]
	}
	return filepath.FromSlash(path)
}
