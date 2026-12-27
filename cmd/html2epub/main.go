// Command html2epub converts a web page or a local HTML file into an EPUB book.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/pflag"

	"html2epub/internal/convert"
)

// version can be overridden with -ldflags "-X main.version=v1.0.0".
var version = "dev"

const usage = `html2epub converts a web page or a local HTML file into an EPUB book.

Usage:
  html2epub [flags] <url | file.html>

Examples:
  html2epub https://go.dev/blog/go1.22
  html2epub -o book.epub page.html
  html2epub --full --no-images https://example.com/docs

Flags:
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run returns the process exit code: 0 success, 1 failure, 2 usage error, 130 interrupted.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var opts convert.Options
	var quiet, showVersion bool

	flags := pflag.NewFlagSet("html2epub", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	flags.StringVarP(&opts.Output, "output", "o", "", "output file (default: <title>.epub)")
	flags.BoolVar(&opts.Full, "full", false, "keep the whole page instead of the main article only")
	flags.BoolVar(&opts.NoImages, "no-images", false, "do not embed images")
	flags.StringVar(&opts.Title, "title", "", "book title (default: page title)")
	flags.StringVar(&opts.Author, "author", "", "book author (default: page author)")
	flags.StringVar(&opts.Lang, "lang", "", "book language, e.g. en or it (default: page language)")
	flags.BoolVarP(&opts.Force, "force", "f", false, "overwrite the output file if it exists")
	flags.BoolVarP(&quiet, "quiet", "q", false, "do not print warnings")
	flags.DurationVar(&opts.Timeout, "timeout", 30*time.Second, "timeout of each HTTP request")
	flags.BoolVar(&showVersion, "version", false, "print the version and exit")

	usageError := func(err error) int {
		fmt.Fprintf(stderr, "html2epub: %v\nRun 'html2epub --help' for usage.\n", err)
		return 2
	}

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			fmt.Fprint(stdout, usage+flags.FlagUsages())
			return 0
		}
		return usageError(err)
	}
	if showVersion {
		fmt.Fprintln(stdout, "html2epub", version)
		return 0
	}
	if flags.NArg() != 1 {
		return usageError(fmt.Errorf("expected exactly one URL or file, got %d", flags.NArg()))
	}
	opts.Input = flags.Arg(0)

	warn := func(format string, args ...any) {
		if !quiet {
			fmt.Fprintf(stderr, "warning: "+format+"\n", args...)
		}
	}

	path, err := convert.Run(ctx, opts, warn)
	if ctx.Err() != nil {
		fmt.Fprintln(stderr, "html2epub: interrupted")
		return 130
	}
	if err != nil {
		fmt.Fprintf(stderr, "html2epub: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, path)
	return 0
}
