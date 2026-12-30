// Command format checks and formats allowlist and blocklist files.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/OpenCIDN/matchlist"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run returns the exit code: 1 if a file is invalid, or not formatted with -l,
// and 2 if the usage is wrong.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("format", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: format [flags] [file ...]")
		fmt.Fprintln(stderr, "Prints the formatted files, or the standard input if there are none.")
		flags.PrintDefaults()
	}
	write := flags.Bool("w", false, "write the result to the file instead of printing it")
	list := flags.Bool("l", false, "list the files that are not formatted instead, and exit with 1 if there are any")
	prune := flags.Bool("prune", false, "also remove rules that another rule covers, and print them to the standard error")
	if err := flags.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil {
		return 2
	}

	if flags.NArg() == 0 {
		if *write {
			fmt.Fprintln(stderr, "-w needs a file")
			return 2
		}
		data, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return process("<stdin>", data, false, *list, *prune, stdout, stderr)
	}

	code := 0
	for _, name := range flags.Args() {
		data, err := os.ReadFile(name)
		if err != nil {
			fmt.Fprintln(stderr, err)
			code = 1
			continue
		}
		code = max(code, process(name, data, *write, *list, *prune, stdout, stderr))
	}
	return code
}

func process(name string, data []byte, write, list, prune bool, stdout, stderr io.Writer) int {
	l, err := matchlist.Parse(data)
	if err != nil {
		for _, err := range err.(interface{ Unwrap() []error }).Unwrap() {
			fmt.Fprintf(stderr, "%s: %v\n", name, err)
		}
		return 1
	}
	if prune {
		for _, r := range l.Redundant() {
			fmt.Fprintf(stderr, "%s: %v\n", name, r)
		}
		l = l.Prune()
	}
	out := l.Format()

	changed := !bytes.Equal(data, out)
	code := 0
	if list && changed {
		fmt.Fprintln(stdout, name)
		code = 1
	}
	if write && changed {
		// The file exists, so its permissions are kept.
		err = os.WriteFile(name, out, 0o644)
	} else if !write && !list {
		_, err = stdout.Write(out)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return code
}
