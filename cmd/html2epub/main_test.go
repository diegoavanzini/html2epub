package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tinyPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

func pngBytes(t *testing.T) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(tinyPNG)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// readEpub returns the files of the book, checking that the XML ones are well formed.
func readEpub(t *testing.T, path string) map[string]string {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	files := map[string]string{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(data)

		if ext := filepath.Ext(f.Name); ext == ".xhtml" || ext == ".opf" || ext == ".ncx" {
			dec := xml.NewDecoder(bytes.NewReader(data))
			for {
				if _, err := dec.Token(); errors.Is(err, io.EOF) {
					break
				} else if err != nil {
					t.Fatalf("%s is not well formed: %v\n%s", f.Name, err, data)
				}
			}
		}
	}
	return files
}

func assertContains(t *testing.T, name, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%s does not contain %q:\n%s", name, w, got)
		}
	}
}

func assertNotContains(t *testing.T, name, got string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(got, u) {
			t.Errorf("%s contains %q:\n%s", name, u, got)
		}
	}
}

func TestRun_localFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "my dot.png"), pngBytes(t))
	input := filepath.Join(dir, "page.html")
	writeFile(t, input, []byte(`<!DOCTYPE html><html lang="it"><head><title>Il mio libro</title></head><body>
<form><p>Perché <a href="#2 part">vai alla seconda</a> e <a href="#missing">qui</a></p><input value="x"></form>
<script>alert(1)</script>
<div><h1>Uno</h1><img src="my%20dot.png" alt="punto"><img src="nope.png" alt="assente"><custom @click="x">testo &amp; altro`+"\x01"+`</custom></div>
<section><h2 id="2 part">Due</h2><p>fine <a href="javascript:void(0)">js</a></p></section>
</body></html>`))
	output := filepath.Join(dir, "out.epub")

	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{input, "--full", "-o", output}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d: %s", code, &stderr)
	}
	assertContains(t, "stderr", stderr.String(), "nope.png")

	files := readEpub(t, output)
	opening := files["EPUB/xhtml/chapter-001.xhtml"]
	first := files["EPUB/xhtml/chapter-002.xhtml"]
	second := files["EPUB/xhtml/chapter-003.xhtml"]

	assertContains(t, "opening chapter", opening, "Il mio libro", "Perché", `href="chapter-003.xhtml#id-2-part"`, "<a>qui</a>")
	assertContains(t, "first chapter", first, "Uno", `src="../images/image-0001.png"`, "[assente]", "testo &amp; altro")
	assertContains(t, "second chapter", second, `id="id-2-part"`, "<a>js</a>")
	assertNotContains(t, "book", opening+first+second, "alert", "<input", "<form", "@click", "file:")
	if _, ok := files["EPUB/images/image-0001.png"]; !ok {
		t.Error("image not embedded")
	}
	assertContains(t, "table of contents", files["EPUB/nav.xhtml"], "chapter-001.xhtml", ">Uno<", ">Due<")

	stderr.Reset()
	if code := run(t.Context(), []string{input, "-o", output}, &stdout, &stderr); code != 1 {
		t.Errorf("overwrite without --force: exit code %d, want 1", code)
	}
	assertContains(t, "stderr", stderr.String(), "already exists")
}

func TestRun_url(t *testing.T) {
	t.Parallel()
	secret := filepath.Join(t.TempDir(), "secret.png")
	writeFile(t, secret, pngBytes(t))
	secretURL := "file:///" + strings.TrimPrefix(filepath.ToSlash(secret), "/")
	image := pngBytes(t)

	paragraph := "<p>" + strings.Repeat("This is a long sentence of the article, with commas, words and meaning. ", 8) + "</p>"
	mux := http.NewServeMux()
	mux.HandleFunc("/img/a.png", func(w http.ResponseWriter, _ *http.Request) { w.Write(image) })
	mux.HandleFunc("/post", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		io.WriteString(w, `<html><head><title>Remote post</title></head><body>
<nav><a href="/">SITE MENU</a></nav>
<article>`+paragraph+paragraph+`
<div><h2>Wrapped heading</h2><span>[<a href="/edit">edit</a>]</span></div>
<p>Caf`+"\xe9"+` <a href="/other">other page</a></p>
<img src="/img/a.png" alt="ok">
<img src="`+secretURL+`" alt="stolen">
`+paragraph+`</article>
<footer>FOOTER LINKS</footer></body></html>`)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	output := filepath.Join(t.TempDir(), "out.epub")
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"-o", output, server.URL + "/post"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d: %s", code, &stderr)
	}
	assertContains(t, "stderr", stderr.String(), "local files cannot be referenced")

	files := readEpub(t, output)
	content := files["EPUB/xhtml/chapter-001.xhtml"] + files["EPUB/xhtml/chapter-002.xhtml"]
	assertContains(t, "table of contents", files["EPUB/nav.xhtml"], ">Wrapped heading<")
	assertContains(t, "chapter", content, "Remote post", "Café", `href="`+server.URL+`/other"`, `src="../images/image-0001.png"`, "[stolen]")
	assertNotContains(t, "chapter", content, "SITE MENU", "FOOTER LINKS")

	images := 0
	for name := range files {
		if strings.HasPrefix(name, "EPUB/images/") {
			images++
		}
	}
	if images != 1 {
		t.Errorf("embedded %d images, want 1", images)
	}
}
