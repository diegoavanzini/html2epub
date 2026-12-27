// Package source reads the input page and the resources it references,
// from the web or from disk.
package source

import (
	"bytes"
	"context"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"

	"html2epub/internal/dom"
)

const maxPageSize = 20 << 20

// Page is a parsed input document.
type Page struct {
	Doc   *html.Node
	URL   *url.URL // where the document was loaded from
	Base  *url.URL // base of relative references, honoring <base href>
	Local bool     // loaded from disk, so it may reference local files

	client *http.Client
}

// Load reads and parses the page at input, which is a URL or a file path.
// The client is also used to fetch the resources of the page.
func Load(ctx context.Context, client *http.Client, input string) (*Page, error) {
	var (
		data        []byte
		contentType string
		err         error
	)
	p := Page{client: client}
	lower := strings.ToLower(input)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		data, contentType, p.URL, err = download(ctx, client, input, "text/html,application/xhtml+xml", "", maxPageSize)
		if err != nil {
			return nil, err
		}
		if mediaType, _, err := mime.ParseMediaType(contentType); err == nil &&
			mediaType != "text/html" && mediaType != "application/xhtml+xml" {
			return nil, fmt.Errorf("not an HTML page (content type %s)", mediaType)
		}
	} else {
		abs, err := filepath.Abs(input)
		if err != nil {
			return nil, fmt.Errorf("resolving path: %w", err)
		}
		data, err = readFile(abs, maxPageSize)
		if err != nil {
			return nil, err
		}
		p.URL = fileURL(abs)
		p.Local = true
	}

	p.Doc, err = parseHTML(data, contentType)
	if err != nil {
		return nil, err
	}

	p.Base = p.URL
	if base := dom.Find(p.Doc, atom.Base); base != nil && dom.Attr(base, "href") != "" {
		if u, err := p.URL.Parse(dom.Attr(base, "href")); err == nil {
			p.Base = u
		}
	}
	return &p, nil
}

func parseHTML(data []byte, contentType string) (*html.Node, error) {
	encoding, _, certain := charset.DetermineEncoding(data, contentType)
	// DetermineEncoding only inspects the first KB and then guesses windows-1252.
	if certain || !utf8.Valid(data) {
		decoded, err := encoding.NewDecoder().Bytes(data)
		if err != nil {
			return nil, fmt.Errorf("decoding page: %w", err)
		}
		data = decoded
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))

	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}
	return doc, nil
}
