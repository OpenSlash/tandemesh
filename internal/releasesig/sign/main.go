// Command sign signs a release's agentd-checksums.txt for the release
// pipeline:
//
//	TANDEMESH_UPDATE_KEY=<base64 seed> go run ./internal/releasesig/sign -version 0.2.0 -file dist/agentd-checksums.txt > dist/agentd-checksums.txt.sig
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/OpenSlash/tandemesh/internal/releasesig"
)

func main() {
	version := flag.String("version", "", "release version, without the leading v")
	file := flag.String("file", releasesig.ChecksumsFile, "checksums file to sign")
	flag.Parse()
	key := os.Getenv("TANDEMESH_UPDATE_KEY")
	if key == "" {
		fmt.Fprintln(os.Stderr, "TANDEMESH_UPDATE_KEY must hold the release signing key")
		os.Exit(2)
	}
	checksums, err := os.ReadFile(*file)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sig, err := releasesig.Sign(*version, checksums, key)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(sig)
}
