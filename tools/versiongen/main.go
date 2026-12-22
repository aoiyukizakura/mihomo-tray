// Command versiongen prints the validated version for the current Git work tree.
package main

import (
	"flag"
	"fmt"
	"os"

	"mihomo-tray/internal/versiongen"
)

func main() {
	release := flag.Bool("release", false, "require a clean work tree")
	dir := flag.String("C", ".", "repository work tree")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "versiongen: unexpected arguments")
		os.Exit(2)
	}
	version, err := versiongen.Resolve(*dir, *release)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(version)
}
