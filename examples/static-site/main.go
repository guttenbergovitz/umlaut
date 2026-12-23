// Command static-site builds a static website from a public snapshot. It reads only the objects that
// umlaut writes for public readers (manifest.json, <type>/index.json, <type>/<id>.json) and writes HTML.
// It needs no umlaut server and no database, so the result can be served by any static host or CDN.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	snapshot := flag.String("snapshot", "", "directory holding the public snapshot (required)")
	out := flag.String("out", "", "directory to write the site into (required)")
	flag.Parse()
	if *snapshot == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "usage: static-site -snapshot DIR -out DIR")
		os.Exit(2)
	}
	if err := Build(*snapshot, *out); err != nil {
		fmt.Fprintln(os.Stderr, "static-site:", err)
		os.Exit(1)
	}
}
