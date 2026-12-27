package book

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"html2epub/internal/dom"
)

// Link points the in-page links ("#<original id>") to the chapter that contains
// their target. ids maps the original ids to the ids found in the chapters.
func Link(chapters []*Chapter, ids map[string]string) {
	location := map[string]string{}
	var links []*html.Node
	owner := map[*html.Node]string{}

	for _, c := range chapters {
		for _, root := range c.Nodes {
			visit := func(n *html.Node) {
				if id := dom.Attr(n, "id"); id != "" {
					location[id] = c.File
				}
				if n.DataAtom == atom.A && strings.HasPrefix(dom.Attr(n, "href"), "#") {
					links = append(links, n)
					owner[n] = c.File
				}
			}
			visit(root)
			for n := range root.Descendants() {
				visit(n)
			}
		}
	}

	for _, link := range links {
		id, known := ids[strings.TrimPrefix(dom.Attr(link, "href"), "#")]
		file, present := location[id]
		switch {
		case !known || !present:
			dom.RemoveAttr(link, "href")
		case file == owner[link]:
			dom.SetAttr(link, "href", "#"+id)
		default:
			dom.SetAttr(link, "href", file+"#"+id)
		}
	}
}
