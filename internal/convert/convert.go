// Package convert turns a web page or a local HTML file into an EPUB book.
package convert

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"time"

	"html2epub/internal/article"
	"html2epub/internal/book"
	"html2epub/internal/dom"
	"html2epub/internal/epubfile"
	"html2epub/internal/images"
	"html2epub/internal/source"
)

// Options configures a conversion. Only Input is required.
type Options struct {
	Input  string // URL or path of the HTML file
	Output string // default: named after the title
	Title  string // default: title of the page
	Author string // default: author of the page
	Lang   string // default: language of the page

	Full     bool // keep the whole page instead of the main article
	NoImages bool
	Force    bool          // overwrite the output file
	Timeout  time.Duration // of each HTTP request
}

// WarnFunc receives the problems that do not stop the conversion.
type WarnFunc func(format string, args ...any)

// Run creates the EPUB and returns its path.
func Run(ctx context.Context, opts Options, warn WarnFunc) (string, error) {
	if opts.Output != "" && !opts.Force {
		if err := checkNotExists(opts.Output); err != nil {
			return "", err
		}
	}

	client := &http.Client{Timeout: opts.Timeout}
	page, err := source.Load(ctx, client, opts.Input)
	if err != nil {
		return "", fmt.Errorf("loading %s: %w", opts.Input, err)
	}

	meta, chapters, err := prepare(page, opts, warn)
	if err != nil {
		return "", err
	}

	output := opts.Output
	if output == "" {
		output = epubfile.Filename(meta.Title)
		if !opts.Force {
			if err := checkNotExists(output); err != nil {
				return "", err
			}
		}
	}

	// Holds the files that are read only when the book is written.
	workDir, err := os.MkdirTemp("", "html2epub-*")
	if err != nil {
		return "", fmt.Errorf("creating temporary directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(workDir); err != nil {
			warn("removing temporary directory: %v", err)
		}
	}()

	file, err := epubfile.New(meta, workDir)
	if err != nil {
		return "", err
	}
	if opts.NoImages {
		images.Remove(chapters)
	} else if err := images.Embed(ctx, page, file, chapters, workDir, warn); err != nil {
		return "", fmt.Errorf("embedding images: %w", err)
	}
	if err := file.AddChapters(chapters); err != nil {
		return "", err
	}
	if err := file.Save(output); err != nil {
		return "", fmt.Errorf("writing %s: %w", output, err)
	}
	return output, nil
}

// prepare turns the page into the metadata and chapters of the book.
func prepare(page *source.Page, opts Options, warn WarnFunc) (book.Metadata, []*book.Chapter, error) {
	meta, content, fallback := article.Extract(page, opts.Full)
	if fallback {
		warn("could not isolate the main article, keeping the whole page")
	}
	if opts.Title != "" {
		meta.Title = opts.Title
	}
	if opts.Author != "" {
		meta.Author = opts.Author
	}
	if opts.Lang != "" {
		meta.Lang = opts.Lang
	}

	nodes, ids := article.Sanitize(page, content)
	if !dom.HasContent(nodes...) {
		return meta, nil, errors.New("no readable content found (pages rendered by JavaScript are not supported; try --full)")
	}

	// The address of a local page would disclose a path of this computer.
	var origin *url.URL
	if !page.Local {
		origin = page.URL
	}
	chapters := book.Split(nodes, meta, origin)
	book.Link(chapters, ids)
	return meta, chapters, nil
}

func checkNotExists(path string) error {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("checking output file: %w", err)
	}
	return fmt.Errorf("%s already exists (use --force to overwrite)", path)
}
