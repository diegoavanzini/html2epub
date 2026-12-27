// Package dom provides small helpers to build and query HTML trees.
package dom

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Element returns a new element with the given children.
func Element(name string, children ...*html.Node) *html.Node {
	n := &html.Node{Type: html.ElementNode, Data: name, DataAtom: atom.Lookup([]byte(name))}
	for _, child := range children {
		n.AppendChild(child)
	}
	return n
}

// Text returns a new text node.
func Text(data string) *html.Node {
	return &html.Node{Type: html.TextNode, Data: data}
}

// Attr returns the value of an attribute, or "" if it is missing.
func Attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// SetAttr adds or replaces an attribute.
func SetAttr(n *html.Node, key, value string) {
	for i := range n.Attr {
		if n.Attr[i].Key == key {
			n.Attr[i].Val = value
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: key, Val: value})
}

// RemoveAttr deletes an attribute, if present.
func RemoveAttr(n *html.Node, key string) {
	for i := range n.Attr {
		if n.Attr[i].Key == key {
			n.Attr = append(n.Attr[:i], n.Attr[i+1:]...)
			return
		}
	}
}

// FindAll returns the elements of the given type, including the roots themselves.
func FindAll(a atom.Atom, roots ...*html.Node) []*html.Node {
	var found []*html.Node
	for _, root := range roots {
		if root.Type == html.ElementNode && root.DataAtom == a {
			found = append(found, root)
		}
		for n := range root.Descendants() {
			if n.Type == html.ElementNode && n.DataAtom == a {
				found = append(found, n)
			}
		}
	}
	return found
}

// Find returns the first descendant element of the given type, or nil.
func Find(root *html.Node, a atom.Atom) *html.Node {
	for n := range root.Descendants() {
		if n.Type == html.ElementNode && n.DataAtom == a {
			return n
		}
	}
	return nil
}

// TextContent returns the text of a node and its descendants, with spaces collapsed.
func TextContent(n *html.Node) string {
	var b strings.Builder
	if n.Type == html.TextNode {
		b.WriteString(n.Data)
	}
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		}
	}
	return CollapseSpaces(b.String())
}

// CollapseSpaces trims s and replaces runs of white space with a single space.
func CollapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// HasContent reports whether there is any visible text or image.
func HasContent(nodes ...*html.Node) bool {
	for _, n := range nodes {
		if TextContent(n) != "" || len(FindAll(atom.Img, n)) > 0 {
			return true
		}
	}
	return false
}

// CleanText removes the characters that are not allowed in XML.
func CleanText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			return r
		case r < 0x20 || r == 0xFFFE || r == 0xFFFF:
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "\uFFFD"))
}
