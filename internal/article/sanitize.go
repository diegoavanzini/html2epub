package article

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"html2epub/internal/dom"
	"html2epub/internal/source"
)

var (
	// keptElements maps allowed HTML elements to the element written in the book.
	// Unlisted elements are replaced by their children.
	keptElements = map[string]string{
		"a": "a", "abbr": "abbr", "address": "address", "b": "b", "bdi": "bdi", "bdo": "bdo",
		"blockquote": "blockquote", "br": "br", "caption": "caption", "cite": "cite", "code": "code",
		"col": "col", "colgroup": "colgroup", "dd": "dd", "del": "del", "dfn": "dfn", "div": "div",
		"dl": "dl", "dt": "dt", "em": "em", "figcaption": "figcaption", "figure": "figure",
		"h1": "h1", "h2": "h2", "h3": "h3", "h4": "h4", "h5": "h5", "h6": "h6", "hr": "hr", "i": "i",
		"img": "img", "ins": "ins", "kbd": "kbd", "li": "li", "mark": "mark", "ol": "ol", "p": "p",
		"pre": "pre", "q": "q", "rp": "rp", "rt": "rt", "ruby": "ruby", "s": "s", "samp": "samp",
		"small": "small", "span": "span", "strong": "strong", "sub": "sub", "sup": "sup",
		"table": "table", "tbody": "tbody", "td": "td", "tfoot": "tfoot", "th": "th",
		"thead": "thead", "tr": "tr", "u": "u", "ul": "ul", "var": "var", "wbr": "wbr",

		// Sectioning elements have nesting rules that real pages often break.
		"article": "div", "aside": "div", "footer": "div", "header": "div", "main": "div",
		"nav": "div", "section": "div",
		"menu": "ul",
	}

	// droppedElements are removed together with their content.
	droppedElements = map[string]bool{
		"annotation": true, "annotation-xml": true, "applet": true, "audio": true, "base": true,
		"button": true, "canvas": true, "embed": true, "frame": true, "frameset": true, "head": true,
		"iframe": true, "input": true, "link": true, "meta": true, "noscript": true, "object": true,
		"option": true, "script": true, "select": true, "style": true, "svg": true,
		"template": true, "textarea": true, "title": true, "video": true,
	}

	validID = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_.\-]*$`)
)

type sanitizer struct {
	page *source.Page
	used map[string]bool   // ids already written
	ids  map[string]string // original id -> written id
}

// Sanitize copies the content into nodes that are safe to serialize as XHTML.
// It also returns the mapping from original ids to the ids in the copy.
// In-page links are left as "#<original id>" for book.Link to resolve.
func Sanitize(p *source.Page, content *html.Node) ([]*html.Node, map[string]string) {
	s := &sanitizer{page: p, used: map[string]bool{}, ids: map[string]string{}}
	var nodes []*html.Node
	if content.DataAtom == atom.Body || content.Type == html.DocumentNode {
		for child := range content.ChildNodes() {
			nodes = append(nodes, s.clean(child)...)
		}
	} else {
		nodes = s.clean(content)
	}
	return nodes, s.ids
}

func (s *sanitizer) clean(n *html.Node) []*html.Node {
	switch n.Type {
	case html.TextNode:
		return []*html.Node{dom.Text(dom.CleanText(n.Data))}
	case html.ElementNode, html.DocumentNode:
	default:
		return nil
	}

	tag := strings.ToLower(n.Data)
	if droppedElements[tag] {
		return nil
	}
	if tag == "math" && dom.Attr(n, "alttext") != "" {
		return []*html.Node{dom.Text(dom.CleanText(dom.Attr(n, "alttext")))}
	}

	var children []*html.Node
	for child := range n.ChildNodes() {
		children = append(children, s.clean(child)...)
	}

	name, keep := keptElements[tag]
	if !keep || n.Type == html.DocumentNode {
		return children
	}

	out := dom.Element(name)
	switch name {
	case "img":
		src := s.imageURL(n)
		if src == "" {
			return nil
		}
		dom.SetAttr(out, "src", src)
		dom.SetAttr(out, "alt", dom.CleanText(dom.Attr(n, "alt")))
		copyNumbers(out, n, "width", "height")
	case "a":
		if href := s.link(dom.Attr(n, "href")); href != "" {
			dom.SetAttr(out, "href", href)
		}
	case "td", "th":
		copyNumbers(out, n, "colspan", "rowspan")
	case "ol":
		copyNumbers(out, n, "start")
	}
	if title := dom.CleanText(dom.Attr(n, "title")); title != "" {
		dom.SetAttr(out, "title", title)
	}
	if dir := strings.ToLower(dom.Attr(n, "dir")); dir == "ltr" || dir == "rtl" || dir == "auto" {
		dom.SetAttr(out, "dir", dir)
	}

	id := dom.Attr(n, "id")
	if id == "" && name == "a" {
		id = dom.Attr(n, "name")
	}
	if id = s.uniqueID(id); id != "" {
		dom.SetAttr(out, "id", id)
	}

	switch name {
	case "br", "col", "hr", "img", "wbr":
		return []*html.Node{out}
	case "ul", "ol", "dl", "table", "tbody", "thead", "tfoot", "tr":
		// These are invalid without element children.
		if !hasElement(children) {
			return children
		}
	}
	for _, child := range children {
		out.AppendChild(child)
	}
	return []*html.Node{out}
}

// uniqueID returns a valid XML id for the original one, or "" if it is empty or repeated.
func (s *sanitizer) uniqueID(original string) string {
	if original == "" {
		return ""
	}
	if _, repeated := s.ids[original]; repeated {
		return ""
	}
	id := original
	if !validID.MatchString(id) {
		id = "id-" + strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '.' || r == '-' {
				return r
			}
			return '-'
		}, id)
	}
	for base, i := id, 2; s.used[id]; i++ {
		id = base + "-" + strconv.Itoa(i)
	}
	s.used[id] = true
	s.ids[original] = id
	return id
}

func (s *sanitizer) link(href string) string {
	href = strings.TrimSpace(dom.CleanText(href))
	if href == "" || href == "#" {
		return ""
	}
	u, err := s.page.Base.Parse(href)
	if err != nil {
		return ""
	}
	if strings.HasPrefix(href, "#") ||
		(u.Fragment != "" && (sameDocument(u, s.page.URL) || sameDocument(u, s.page.Base))) {
		return "#" + u.Fragment
	}
	switch u.Scheme {
	case "http", "https", "mailto", "tel":
		return strings.ReplaceAll(u.String(), " ", "%20")
	}
	return ""
}

// imageURL returns the absolute address of an image, looking also at lazy-loading attributes.
func (s *sanitizer) imageURL(n *html.Node) string {
	src := strings.TrimSpace(dom.Attr(n, "src"))
	if src == "" || strings.HasPrefix(src, "data:") {
		for _, key := range []string{"data-src", "data-lazy-src", "data-original"} {
			if value := strings.TrimSpace(dom.Attr(n, key)); value != "" {
				src = value
				break
			}
		}
	}
	if src == "" {
		// Candidates are usually listed from the smallest to the largest.
		for _, candidate := range strings.Split(dom.Attr(n, "srcset")+","+dom.Attr(n, "data-srcset"), ", ") {
			if fields := strings.Fields(candidate); len(fields) > 0 {
				src = strings.Trim(fields[0], ",")
			}
		}
	}
	if src == "" || strings.HasPrefix(src, "data:") {
		return src
	}
	if s.page.Local && strings.HasPrefix(src, "//") {
		src = "https:" + src
	}
	u, err := s.page.Base.Parse(src)
	if err != nil {
		return ""
	}
	u.Fragment = ""
	return u.String()
}

func sameDocument(a, b *url.URL) bool {
	x, y := *a, *b
	x.Fragment, x.RawFragment, y.Fragment, y.RawFragment = "", "", "", ""
	return x.String() == y.String()
}

func copyNumbers(dst, src *html.Node, keys ...string) {
	for _, key := range keys {
		if value, err := strconv.Atoi(strings.TrimSpace(dom.Attr(src, key))); err == nil && value > 0 {
			dom.SetAttr(dst, key, strconv.Itoa(value))
		}
	}
}

func hasElement(nodes []*html.Node) bool {
	for _, n := range nodes {
		if n.Type == html.ElementNode {
			return true
		}
	}
	return false
}
