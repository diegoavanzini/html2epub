// Package book models the content of a book: its metadata, its chapters and
// the links between them.
package book

import "golang.org/x/net/html"

// Metadata describes the book.
type Metadata struct {
	Title       string
	Author      string
	Lang        string
	Description string
}

// Chapter is a part of the book, stored in its own file.
type Chapter struct {
	Title string
	File  string
	Nodes []*html.Node
}
