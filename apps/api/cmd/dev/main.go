package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: dev [serve|reset|seed|version]\n")
		os.Exit(2)
	}
	root := findRoot()
	localDir := filepath.Join(root, ".local")
	switch os.Args[1] {
	case "serve":
		_ = os.MkdirAll(localDir, 0o755)
		bin := filepath.Join(localDir, "bin", "arza-dev")
		build := exec.Command("go", "build", "-o", bin, "./cmd/arza")
		build.Dir = filepath.Join(root, "apps", "api")
		build.Stdout = os.Stdout
		build.Stderr = os.Stderr
		if err := build.Run(); err != nil {
			os.Exit(1)
		}
		run := exec.Command(bin, "serve")
		run.Dir = root
		run.Stdout = os.Stdout
		run.Stderr = os.Stderr
		run.Env = append(os.Environ(),
			"ARZA_DATA_DIR="+filepath.Join(localDir, "data"),
			"ARZA_ADDR=127.0.0.1:7700",
			"ARZA_LOG_FORMAT=text",
			"ARZA_ALLOW_PRIVATE_NETWORK=true",
			"ARZA_DEV_AUTO_ACCOUNT=1",
		)
		if err := run.Run(); err != nil {
			os.Exit(1)
		}
	case "reset":
		_ = os.RemoveAll(filepath.Join(localDir, "data"))
		fmt.Println("reset", filepath.Join(localDir, "data"))
	case "seed":
		dir := filepath.Join(localDir, "data")
		if err := seed(context.Background(), dir); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("filled", dir)
	case "version":
		if len(os.Args) < 3 {
			fmt.Fprintf(os.Stderr, "usage: dev version <semver>\n")
			os.Exit(2)
		}
		v := strings.TrimSpace(os.Args[2])
		if !semver.MatchString(v) {
			fmt.Fprintf(os.Stderr, "error: %q is not a version like 1.2.0 (X.Y.Z, no leading v)\n", v)
			os.Exit(2)
		}
		if err := os.WriteFile(filepath.Join(root, "VERSION"), []byte(v+"\n"), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("set VERSION to", v)
	}
}

var semver = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func findRoot() string {
	dir, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(dir, "VERSION")); err == nil {
			return dir
		}
		next := filepath.Dir(dir)
		if next == dir {
			return "."
		}
		dir = next
	}
}
