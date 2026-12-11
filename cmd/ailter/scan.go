package main

import (
	"flag"
	"fmt"
	"io"
	"sort"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/dv-proj/ailter/internal/config"
)

// runScan redacts stdin and prints a findings table to stderr. The table may
// contain original values with -show: local-only output for tuning.
func runScan(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o config.Overrides
	fs.StringVar(&o.Config, "config", "", "path to the JSON config (env AILTER_CONFIG)")
	fs.StringVar(&o.Name, "name", "", "named config of the file (required when there are several)")
	asJSON := fs.Bool("json", false, "treat the input as a request body (JSON)")
	show := fs.Bool("show", false, "show original values in the table (local only)")
	if err := fs.Parse(args); err != nil {
		return exitConfig
	}
	cfg, err := config.Load(o, getenv)
	if err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitConfig
	}
	eng, err := cfg.Engine(nil)
	if err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
		return exitConfig
	}
	in, err := io.ReadAll(stdin)
	if err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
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
		fmt.Fprintln(stderr, "ailter: scan incomplete, output is not fully redacted:", err)
		return exitRuntime
	}
	if _, err := io.WriteString(stdout, out); err != nil {
		fmt.Fprintln(stderr, "ailter:", err)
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
	for _, it := range items {
		loc := it.Path
		if !*asJSON {
			line, col := lineCol(text, it.Offset)
			loc = fmt.Sprintf("%d:%d", line, col)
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

// lineCol converts a byte offset to a 1-based line and rune column.
func lineCol(text string, off int) (int, int) {
	if off > len(text) {
		off = len(text)
	}
	line, start := 1, 0
	for i := 0; i < off; i++ {
		if text[i] == '\n' {
			line++
			start = i + 1
		}
	}
	return line, utf8.RuneCountInString(text[start:off]) + 1
}
