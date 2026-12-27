// Package epubfile writes a book as an EPUB file. It is the only package that
// depends on the EPUB library.
package epubfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/go-shiori/go-epub"
	"golang.org/x/net/html"

	"html2epub/internal/book"
	"html2epub/internal/dom"
)

const stylesheet = `body { line-height: 1.5; }
img { max-width: 100%; height: auto; }
pre { white-space: pre-wrap; font-size: 0.85em; }
code, pre, kbd, samp { font-family: monospace; }
table { border-collapse: collapse; }
td, th { border: 1px solid #999; padding: 0.2em 0.4em; }
blockquote { margin-left: 1em; padding-left: 1em; border-left: 3px solid #999; }
`

// File is an EPUB being assembled.
type File struct {
	epub    *epub.Epub
	workDir string
}

// New returns an empty EPUB. The files added to it are read only by Save, so
// workDir, used for the stylesheet, must exist until then.
func New(meta book.Metadata, workDir string) (*File, error) {
	e, err := epub.NewEpub(meta.Title)
	if err != nil {
		return nil, fmt.Errorf("creating EPUB: %w", err)
	}
	e.SetLang(meta.Lang)
	if meta.Author != "" {
		e.SetAuthor(meta.Author)
	}
	if meta.Description != "" {
		e.SetDescription(meta.Description)
	}
	if err := os.WriteFile(filepath.Join(workDir, "style.css"), []byte(stylesheet), 0o600); err != nil {
		return nil, fmt.Errorf("writing stylesheet: %w", err)
	}
	return &File{epub: e, workDir: workDir}, nil
}

// AddImage adds an image file and returns its path inside the book.
func (f *File) AddImage(path, name string) (string, error) {
	return f.epub.AddImage(path, name)
}

// AddChapters adds the chapters. The table of contents is flat on purpose:
// go-epub v1.2.1 loses nested entries on Windows.
func (f *File) AddChapters(chapters []*book.Chapter) error {
	css, err := f.epub.AddCSS(filepath.Join(f.workDir, "style.css"), "style.css")
	if err != nil {
		return fmt.Errorf("adding stylesheet: %w", err)
	}

	for _, c := range chapters {
		var body strings.Builder
		for _, n := range c.Nodes {
			if err := html.Render(&body, n); err != nil {
				return fmt.Errorf("rendering chapter %q: %w", c.Title, err)
			}
		}
		if _, err := f.epub.AddSection(body.String(), c.Title, c.File, css); err != nil {
			return fmt.Errorf("adding chapter %q: %w", c.Title, err)
		}
	}
	return nil
}

// Save writes to a temporary file first, so a failure leaves no partial book.
func (f *File) Save(path string) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".html2epub-*.tmp")
	if err != nil {
		return fmt.Errorf("creating file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()           // already failing, and possibly closed
			_ = os.Remove(tmp.Name()) // best effort cleanup
		}
	}()

	if _, err := f.epub.WriteTo(tmp); err != nil {
		return fmt.Errorf("generating EPUB: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		return fmt.Errorf("setting permissions: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing file: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("renaming file: %w", err)
	}
	return nil
}

// Filename turns the title into a file name valid on every system.
func Filename(title string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return ' '
		}
		return r
	}, title)
	if runes := []rune(name); len(runes) > 100 {
		name = string(runes[:100])
	}
	name = strings.Trim(dom.CollapseSpaces(name), " .")

	device, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch strings.TrimSpace(device) {
	case "", "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		name = strings.TrimSpace("book " + name)
	}
	return name + ".epub"
}
