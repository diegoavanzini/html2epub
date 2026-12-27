# html2epub

Turn a web page or a saved HTML file into an e-book you can read on an e-reader, phone or tablet.

Long articles and documentation are tiring to read in a browser. `html2epub` is a command line tool that takes one page, keeps the part worth reading and packages it as an EPUB 3 book, with chapters, images and a table of contents.

## How it works

```
 URL or HTML file  ->  extract the article  ->  split into chapters  ->  embed images  ->  book.epub
```

1. **Read** the page from the web or from your disk.
2. **Extract** the main article, leaving out menus, sidebars, ads and scripts.
3. **Split** it into chapters at the main headings.
4. **Embed** the images, so the book can be read offline.
5. **Write** the EPUB file.

## Compile

You need [Go](https://go.dev/dl/) 1.27.4 or later; use the latest patch release to get security fixes. [GNU Make](https://www.gnu.org/software/make/) 4 is optional.

With Make, from the project folder:

```
make build
```

Without Make:

```
go build -o html2epub.exe ./cmd/html2epub   # Windows
go build -o html2epub ./cmd/html2epub       # Linux and macOS
```

Either way you get a single executable in the project folder, with nothing else to install.

Other options:

```
make install            # copy it to the Go bin folder, to run it from anywhere if that folder is in your PATH
make dist               # build for Windows, Linux and macOS into dist/
make dist-linux-amd64   # build for one platform only
make build VERSION=v1.0.0
```

## Use

```
html2epub [options] <url | file.html>
```

The examples below assume `html2epub` is in your PATH. Otherwise, run it from the project folder as `.\html2epub.exe` on Windows or `./html2epub` on Linux and macOS.

### Convert a web page

```
html2epub https://go.dev/blog/slog
```

The tool prints the name of the book it created, named after the page title:

```
Structured Logging with slog - The Go Programming Language.epub
```

### Convert a saved page and choose the file name

```
html2epub page.html -o book.epub
```

### Set the title, author and language

```
html2epub notes.html --title "My notes" --author "Jane Doe" --lang it
```

### Keep the whole page

Use this when the automatic article extraction leaves something out.

```
html2epub --full https://en.wikipedia.org/wiki/EPUB
```

### Make a smaller, text-only book

```
html2epub --no-images https://en.wikipedia.org/wiki/EPUB -o epub-text.epub
```

### Replace an existing book

```
html2epub page.html -o book.epub --force
```

### URLs with special characters

Put quotes around addresses containing `&`, `?` or spaces:

```
html2epub "https://example.com/article?id=12&lang=en"
```

### Convert all the HTML files in a folder

PowerShell:

```powershell
Get-ChildItem *.html | ForEach-Object { html2epub $_.FullName -o "$($_.BaseName).epub" }
```

Linux and macOS shells:

```sh
for f in *.html; do html2epub "$f" -o "${f%.html}.epub"; done
```

### Run without compiling first

```sh
make run ARGS="page.html -o book.epub"
```

### Options

| Option | Default | Description |
| --- | --- | --- |
| `-o`, `--output` | `<title>.epub` | Output file. Its folder must already exist. |
| `--full` | off | Keep the whole page instead of the main article only. |
| `--no-images` | off | Do not embed images. |
| `--title` | page title | Book title. |
| `--author` | page author | Book author. |
| `--lang` | page language, else `en` | Book language, for example `en` or `it`. |
| `-f`, `--force` | off | Overwrite the output file if it exists. |
| `-q`, `--quiet` | off | Do not print warnings. |
| `--timeout` | `30s` | Timeout of each HTTP request. |
| `--version` | | Print the version and exit. |
| `-h`, `--help` | | Print the help and exit. |

Options can be placed before or after the input.

## What to expect in the book

- **Content:** by default only the main article. The page's original styling is replaced by a simple, readable one. Scripts, forms, video, audio and inline SVG drawings are left out.
- **Chapters:** a new one at every `h1` and `h2` heading, listed in a single-level table of contents. The book opens with the title, author and, for web pages, the source address.
- **Images:** JPEG, PNG, GIF, WebP and SVG up to 20 MB each. If one cannot be embedded, you get a warning, its description takes its place and the conversion continues.
- **Links:** links within the page and to websites keep working. Links between local files become plain text.
- **Files:** the book is written in the current folder unless you use `-o`, and an existing file is never overwritten without `--force`.
- **Safety:** a web page can never pull files from your computer into the book. A local page may use remote images, so converting it can access the network.

## Limitations

- Pages that build their content with JavaScript are not supported.
- Pages that require a login cannot be downloaded. Save them from your browser and convert the file.
- One page per book: linked pages are not followed.
- No cover image is generated.
- Article extraction is automatic and can miss parts of unusual pages. Try `--full`.

## Scripting

The path of the book is printed to standard output, while warnings and errors go to standard error. The exit code tells what happened:

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | The conversion failed |
| 2 | Wrong options or arguments |
| 130 | Interrupted (Ctrl+C) |

## Development

The code is split into packages, one for each responsibility:

| Package | Responsibility |
| --- | --- |
| `cmd/html2epub` | Command line: options, messages and exit codes |
| `internal/convert` | The conversion, step by step |
| `internal/source` | Reading pages, files and URLs, and the local file safety rules |
| `internal/article` | Extracting the article and cleaning it into XHTML |
| `internal/book` | Metadata, chapters and the links between them |
| `internal/images` | Downloading and embedding images |
| `internal/epubfile` | Writing the EPUB file |
| `internal/dom` | Small helpers for HTML trees |

Run `make` to list all targets. The most common ones:

| Command | Description |
| --- | --- |
| `make check` | Format check, vet, staticcheck and tests |
| `make test` | Tests only |
| `make cover` | Coverage report in `coverage.html` |
| `make vuln` | Scan for known vulnerabilities |
| `make clean` | Remove the executable, `dist/` and coverage files |

`lint` and `vuln` download their tool on first use. `test-race` needs a C compiler such as GCC.
