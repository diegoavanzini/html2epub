// Package images downloads the images of the chapters and embeds them in the book.
package images

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"html2epub/internal/book"
	"html2epub/internal/dom"
)

const (
	maxImageSize      = 20 << 20
	parallelDownloads = 6
	// Formats every EPUB 3 reader must support. Asking for them avoids AVIF.
	imageAccept = "image/webp,image/png,image/jpeg,image/gif,image/svg+xml"
)

// Fetcher reads the resources referenced by a page.
type Fetcher interface {
	Fetch(ctx context.Context, address, accept string, limit int64) ([]byte, error)
}

// Adder stores an image file in the book and returns its path inside the book.
type Adder interface {
	AddImage(path, name string) (string, error)
}

type imageFile struct {
	path string
	err  error
}

// Embed downloads the images into dir and adds them to the book. An image that
// cannot be embedded is replaced by its alternative text.
func Embed(ctx context.Context, fetcher Fetcher, adder Adder, chapters []*book.Chapter, dir string, warn func(format string, args ...any)) error {
	images := find(chapters)

	var sources []string
	seen := map[string]bool{}
	for _, img := range images {
		if src := dom.Attr(img, "src"); !seen[src] {
			seen[src] = true
			sources = append(sources, src)
		}
	}

	files := make([]imageFile, len(sources))
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallelDownloads)
	for i, src := range sources {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			files[i] = save(ctx, fetcher, src, filepath.Join(dir, fmt.Sprintf("image-%04d", i+1)))
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}

	internal := map[string]string{}
	for i, src := range sources {
		if files[i].err != nil {
			warn("skipping image %s: %v", shorten(src), files[i].err)
			continue
		}
		name, err := adder.AddImage(files[i].path, filepath.Base(files[i].path))
		if err != nil {
			return fmt.Errorf("adding image %s: %w", shorten(src), err)
		}
		internal[src] = name
	}

	for _, img := range images {
		if name, ok := internal[dom.Attr(img, "src")]; ok {
			dom.SetAttr(img, "src", name)
		} else {
			replace(chapters, img, dom.Attr(img, "alt"))
		}
	}
	return nil
}

// Remove drops all the images from the chapters.
func Remove(chapters []*book.Chapter) {
	for _, img := range find(chapters) {
		replace(chapters, img, "")
	}
}

func find(chapters []*book.Chapter) []*html.Node {
	var images []*html.Node
	for _, c := range chapters {
		images = append(images, dom.FindAll(atom.Img, c.Nodes...)...)
	}
	return images
}

// replace drops an image, leaving the replacement text if not empty.
func replace(chapters []*book.Chapter, img *html.Node, replacement string) {
	var node *html.Node
	if replacement != "" {
		node = dom.Element("span", dom.Text("["+replacement+"]"))
	}
	if parent := img.Parent; parent != nil {
		if node != nil {
			parent.InsertBefore(node, img)
		}
		parent.RemoveChild(img)
		return
	}
	for _, c := range chapters {
		for i, n := range c.Nodes {
			if n == img {
				if node == nil {
					node = dom.Text("")
				}
				c.Nodes[i] = node
				return
			}
		}
	}
}

func save(ctx context.Context, fetcher Fetcher, src, pathWithoutExt string) imageFile {
	data, err := fetcher.Fetch(ctx, src, imageAccept, maxImageSize)
	if err != nil {
		return imageFile{err: err}
	}
	ext := extension(data)
	if ext == "" {
		return imageFile{err: errors.New("unsupported image format")}
	}
	path := pathWithoutExt + ext
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return imageFile{err: fmt.Errorf("saving: %w", err)}
	}
	return imageFile{path: path}
}

// extension returns "" for content that cannot be embedded.
func extension(data []byte) string {
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	}
	start := bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\ufeff")), " \t\r\n")
	if (bytes.HasPrefix(start, []byte("<svg")) || bytes.HasPrefix(start, []byte("<?xml"))) &&
		bytes.Contains(data, []byte("<svg")) && !bytes.Contains(data, []byte("<script")) {
		return ".svg"
	}
	return ""
}

func shorten(s string) string {
	const limit = 100
	if len(s) <= limit {
		return s
	}
	return strings.ToValidUTF8(s[:limit], "") + "..."
}
