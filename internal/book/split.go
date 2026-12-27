package book

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"html2epub/internal/dom"
)

// Split starts a new chapter at every h1 and h2. The book opens with the title,
// author and origin, followed by whatever precedes the first heading. origin is
// the address of the page, or nil if it must not appear in the book.
func Split(nodes []*html.Node, meta Metadata, origin *url.URL) []*Chapter {
	current := &Chapter{Title: meta.Title}
	chapters := []*Chapter{current}

	for _, n := range flatten(nodes) {
		if isChapterHeading(n) && dom.TextContent(n) != "" {
			// Anchors right before a heading belong to the new chapter.
			keep := len(current.Nodes)
			for keep > 0 && isAnchor(current.Nodes[keep-1]) {
				keep--
			}
			next := &Chapter{Title: dom.TextContent(n), Nodes: slices.Clone(current.Nodes[keep:])}
			current.Nodes = current.Nodes[:keep]
			current = next
			chapters = append(chapters, current)
		}
		current.Nodes = append(current.Nodes, n)
	}

	chapters = addTitleBlock(chapters, meta, origin)

	for i, c := range chapters {
		c.File = fmt.Sprintf("chapter-%03d.xhtml", i+1)
	}
	return chapters
}

func addTitleBlock(chapters []*Chapter, meta Metadata, origin *url.URL) []*Chapter {
	var details []*html.Node
	if meta.Author != "" {
		details = append(details, dom.Element("p", dom.Element("em", dom.Text(meta.Author))))
	}
	if origin != nil {
		link := dom.Element("a", dom.Text(origin.Redacted()))
		target := *origin
		target.User = nil
		dom.SetAttr(link, "href", target.String())
		details = append(details, dom.Element("p", dom.Element("small", link)))
	}

	opening := chapters[0]
	// Avoid repeating the title when the content already starts with it.
	if len(chapters) > 1 && !dom.HasContent(opening.Nodes...) && strings.EqualFold(chapters[1].Title, meta.Title) {
		first := chapters[1]
		heading := slices.IndexFunc(first.Nodes, isChapterHeading)
		first.Nodes = slices.Insert(first.Nodes, heading+1, details...)
		first.Nodes = append(opening.Nodes, first.Nodes...)
		return chapters[1:]
	}
	block := append([]*html.Node{dom.Element("h1", dom.Text(meta.Title))}, details...)
	opening.Nodes = append(block, opening.Nodes...)
	return chapters
}

// flatten unwraps the containers that hold headings, so that they become siblings.
func flatten(nodes []*html.Node) []*html.Node {
	var flat []*html.Node
	for _, n := range nodes {
		if n.DataAtom != atom.Div || len(dom.FindAll(atom.H1, n))+len(dom.FindAll(atom.H2, n)) == 0 {
			flat = append(flat, n)
			continue
		}
		if id := dom.Attr(n, "id"); id != "" {
			anchor := dom.Element("div")
			dom.SetAttr(anchor, "id", id)
			flat = append(flat, anchor)
		}
		var children []*html.Node
		for n.FirstChild != nil {
			child := n.FirstChild
			n.RemoveChild(child)
			children = append(children, child)
		}
		flat = append(flat, flatten(children)...)
	}
	return flat
}

func isChapterHeading(n *html.Node) bool {
	return n.DataAtom == atom.H1 || n.DataAtom == atom.H2
}

// isAnchor reports whether a top level node is blank or an empty link target.
func isAnchor(n *html.Node) bool {
	if n.Type == html.TextNode {
		return strings.TrimSpace(n.Data) == ""
	}
	return dom.Attr(n, "id") != "" && n.FirstChild == nil
}
