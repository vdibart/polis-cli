package cmd

import (
	"flag"
	"reflect"
	"testing"
)

// A command's flags are read wherever they are written: `polis post file.md
// --path /x` as `polis post --path /x file.md`.
func TestFlagsFirstReadsFlagsAfterTheFile(t *testing.T) {
	fs := flag.NewFlagSet("post", flag.ContinueOnError)
	path := fs.String("path", "", "")
	name := fs.String("filename", "", "")
	quiet := fs.Bool("quiet", false, "")
	if err := fs.Parse(flagsFirst(fs, []string{"b.md", "--path", "/writing/x", "--quiet", "--filename=y", "extra.md"})); err != nil {
		t.Fatal(err)
	}
	if *path != "/writing/x" || *name != "y" || !*quiet {
		t.Errorf("path=%q filename=%q quiet=%v", *path, *name, *quiet)
	}
	if got := fs.Args(); !reflect.DeepEqual(got, []string{"b.md", "extra.md"}) {
		t.Errorf("positional = %v", got)
	}
	// An unknown flag stays where it was (the parser reports it).
	fs2 := flag.NewFlagSet("post", flag.ContinueOnError)
	fs2.String("path", "", "")
	if got := flagsFirst(fs2, []string{"b.md", "--nope"}); !reflect.DeepEqual(got, []string{"b.md", "--nope"}) {
		t.Errorf("unknown flag moved: %v", got)
	}
}
