package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"
)

// exitCodes
const (
	ExitOK       = 0
	ExitError    = 1
	ExitAuth     = 2
	ExitNotFound = 3
)

// jsonMode is set by the --json flag on the root command.
var jsonMode bool

// printTable writes a tab-separated table to stdout. The first slice is the
// header row; subsequent slices are data rows.
func printTable(rows [][]string) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		for i, col := range row {
			if i > 0 {
				fmt.Fprint(w, "\t")
			}
			fmt.Fprint(w, col)
		}
		fmt.Fprintln(w)
	}
	w.Flush()
}

// printJSON marshals v to stdout as indented JSON.
func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// errorf prints an error message to stderr and returns the exit code.
func errorf(code int, format string, args ...any) int {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	return code
}
