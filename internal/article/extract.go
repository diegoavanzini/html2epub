// Package article selects the content of a page and cleans it into nodes that
// are safe to write as XHTML.
package article

import (
	"path"
	"regexp"
	"strings"
	"unicode"

	"codeberg.org/readeck/go-readability/v2"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"html2epub/internal/book"
	"html2epub/internal/dom"
	"html2epub/internal/source"
)

var languageTag = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// Extract returns the metadata of the page and its main article, or its whole
// body when full is set. fallback reports that no article could be isolated, so
// the whole body was returned instead. It may modify the page.
func Extract(p *source.Page, full bool) (meta book.Metadata, content *html.Node, fallback bool) {
	if !full {
		unwrapHeadings(p.Doc)
	}
	// Metadata is useful in both modes. ParseDocument works on a copy of the tree.
	parser := readability.NewParser()
	parsed, err := parser.ParseDocument(p.Doc, p.URL)
	if err == nil {
		meta.Title = parsed.Title()
		meta.Author = parsed.Byline()
		meta.Lang = parsed.Language()
		meta.Description = parsed.Excerpt()
		if !full {
			content = parsed.Node
		}
	}

	if content == nil {
		fallback = !full
		content = dom.Find(p.Doc, atom.Body)
		if content == nil {
			content = p.Doc
		}
	}

	if meta.Title == "" {
		if title := dom.Find(p.Doc, atom.Title); title != nil {
			meta.Title = dom.TextContent(title)
		}
	}
	if meta.Title == "" {
		name := path.Base(p.URL.Path)
		meta.Title = strings.TrimSuffix(name, path.Ext(name))
		if meta.Title == "" || meta.Title == "/" || meta.Title == "." {
			meta.Title = p.URL.Host
		}
	}
	if meta.Lang == "" {
		if root := dom.Find(p.Doc, atom.Html); root != nil {
			meta.Lang = dom.Attr(root, "lang")
		}
	}
	if !languageTag.MatchString(meta.Lang) {
		meta.Lang = "en"
	}

	meta.Title = dom.CollapseSpaces(dom.CleanText(meta.Title))
	meta.Author = dom.CollapseSpaces(dom.CleanText(meta.Author))
	meta.Description = dom.CollapseSpaces(dom.CleanText(meta.Description))
	return meta, content, fallback
}

// unwrapHeadings replaces containers holding just a heading and its controls
// (like the "[edit]" links of Wikipedia) with the heading. Readability would
// otherwise discard them, headings included, as link clutter.
func unwrapHeadings(root *html.Node) {
	for _, a := range []atom.Atom{atom.H1, atom.H2, atom.H3, atom.H4} {
		for _, heading := range dom.FindAll(a, root) {
			wrapper := heading.Parent
			if wrapper == nil || wrapper.DataAtom != atom.Div || wrapper.Parent == nil || !onlyControls(wrapper, heading) {
				continue
			}
			wrapper.RemoveChild(heading)
			wrapper.Parent.InsertBefore(heading, wrapper)
			wrapper.Parent.RemoveChild(wrapper)
		}
	}
}

// onlyControls reports whether, apart from the heading, n holds nothing but
// links and punctuation.
func onlyControls(n, heading *html.Node) bool {
	for child := range n.ChildNodes() {
		switch {
		case child == heading || child.DataAtom == atom.A:
		case child.Type == html.TextNode:
			if strings.ContainsFunc(child.Data, isLetterOrDigit) {
				return false
			}
		case child.DataAtom == atom.Span:
			if !onlyControls(child, heading) {
				return false
			}
		case child.Type == html.ElementNode:
			return false
		}
	}
	return true
}

func isLetterOrDigit(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
