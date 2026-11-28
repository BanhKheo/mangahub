package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/term"
)

// stdin is shared so input buffered by one prompt is not lost to the next.
var stdin = bufio.NewReader(os.Stdin)

func newTable() *tabwriter.Writer {
	return tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// number formats 1095 as "1,095".
func number(n int32) string {
	s := strconv.Itoa(int(n))
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// chapters formats progress as "1,095/1,100", or "1,095/??" when the total is unknown.
func chapters(current, total int32) string {
	t := "??"
	if total > 0 {
		t = number(total)
	}
	return number(current) + "/" + t
}

func rating(r int32) string {
	if r == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/10", r)
}

func clock(unix int64) string {
	return time.Unix(unix, 0).Format("15:04:05")
}

func dateTime(unix int64) string {
	if unix == 0 {
		return "-"
	}
	return time.Unix(unix, 0).Format("2006-01-02 15:04")
}

// ago formats a past time as "just now", "5 min", "3 hours", "2 days".
func ago(unix int64) string {
	if unix == 0 {
		return "-"
	}
	d := time.Since(time.Unix(unix, 0))
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 24*time.Hour:
		return plural(int(d.Hours()), "hour")
	default:
		return plural(int(d.Hours()/24), "day")
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func statusLabel(s string) string {
	switch s {
	case "plan_to_read":
		return "Plan to Read"
	case "on_hold":
		return "On Hold"
	}
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// readPassword prompts without echo on a terminal, or reads a line from a pipe.
func readPassword(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return string(b), err
	}
	line, err := stdin.ReadString('\n')
	if line = strings.TrimRight(line, "\r\n"); line != "" {
		return line, nil
	}
	if err != nil {
		return "", errors.New("no password given")
	}
	return line, nil
}
