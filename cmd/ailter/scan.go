package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/vocab"
)

// runScan redacts stdin and prints a findings table to stderr. The table may
// contain original values with -show: local-only output for tuning.
func runScan(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet(string(vocab.CmdScan), flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o config.Overrides
	configFlag(fs, &o)
	nameFlag(fs, &o)
	asJSON := fs.Bool(string(vocab.FlagJSON), false, "treat the input as a request body (JSON)")
	show := fs.Bool(string(vocab.FlagShow), false, "show original values in the table (local only)")
	if err := fs.Parse(args); err != nil {
		return exitConfig
	}
	cfg, err := config.Load(o, getenv)
	if err != nil {
		fail(stderr, err)
		return exitConfig
	}
	eng, err := cfg.Engine(nil)
	if err != nil {
		fail(stderr, err)
		return exitConfig
	}
	if fs.NArg() > 1 {
		failf(stderr, "scan takes at most one file argument")
		return exitConfig
	}
	if fs.NArg() == 1 && fs.Arg(0) != "-" {
		f, err := os.Open(fs.Arg(0))
		if err != nil {
			fail(stderr, err)
			return exitRuntime
		}
		defer f.Close()
		stdin = f
	}
	in, err := io.ReadAll(stdin)
	if err != nil {
		fail(stderr, err)
		return exitRuntime
	}
	sess := eng.NewSession()
	sess.WantItems, sess.KeepValues = true, *show
	var out string
	if *asJSON {
		out = string(sess.RedactJSON(in))
	} else {
		out = sess.RedactText(string(in))
	}
	if err := sess.Err(); err != nil {
		failf(stderr, "scan incomplete, output is not fully redacted: %v", err)
		return exitRuntime
	}
	if _, err := io.WriteString(stdout, out); err != nil {
		fail(stderr, err)
		return exitRuntime
	}
	items := sess.Items
	if !*asJSON {
		sort.SliceStable(items, func(i, j int) bool { return items[i].Offset < items[j].Offset })
	}
	tw := tabwriter.NewWriter(stderr, 0, 4, 2, ' ', 0)
	where := "line:col"
	if *asJSON {
		where = "path"
	}
	hdr := "entity\tlabel\t" + where + "\tlen\taction"
	if *show {
		hdr += "\tvalue"
	}
	fmt.Fprintln(tw, hdr)
	text := string(in)
	lc := newLineCol(text)
	for _, it := range items {
		loc := it.Path
		if !*asJSON {
			line, col := lc.at(it.Offset)
			loc = fmt.Sprintf("%d:%d", line, col)
		} else if loc == "" {
			loc = "-"
		}
		row := fmt.Sprintf("%s\t%s\t%s\t%d\t%s", it.Entity, it.Label, loc, it.Len, it.Action)
		if *show {
			row += "\t" + it.Value
		}
		fmt.Fprintln(tw, row)
	}
	tw.Flush()
	if len(sess.Blocked) > 0 {
		return exitBlocked
	}
	return exitOK
}

// lineCounter converts ascending byte offsets to 1-based line and rune
// column in one pass over the text. A smaller offset than the previous one
// restarts the scan.
type lineCounter struct {
	text      string
	pos, line int
	start     int
}

func newLineCol(text string) *lineCounter { return &lineCounter{text: text, line: 1} }

func (c *lineCounter) at(off int) (int, int) {
	if off > len(c.text) {
		off = len(c.text)
	}
	if off < c.pos {
		c.pos, c.line, c.start = 0, 1, 0
	}
	for ; c.pos < off; c.pos++ {
		if c.text[c.pos] == '\n' {
			c.line++
			c.start = c.pos + 1
		}
	}
	return c.line, utf8.RuneCountInString(c.text[c.start:off]) + 1
}
