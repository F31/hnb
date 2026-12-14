// Command provider-scaffold renders a minimal provider skeleton that already
// uses the shared Provider runtime contract. It has no external dependencies:
// the rendered files reference the SDK by module path, but this tool only
// writes text. Generated output is gofmt-clean and parse-checked before write.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/F31/hnb/cmd/provider-scaffold/internal/scaffold"
)

func main() {
	name := flag.String("name", "", "provider name (lowercase, e.g. acme)")
	module := flag.String("module", "", "Go module path for the generated provider")
	roles := flag.String("roles", "gateway", "comma-separated provider roles")
	out := flag.String("out", "", "output directory (required unless -list)")
	list := flag.Bool("list", false, "print the generated file paths and exit")
	force := flag.Bool("force", false, "overwrite existing files")
	flag.Parse()

	if *list {
		for _, path := range scaffold.Paths() {
			fmt.Println(path)
		}
		return
	}

	roleList := splitRoles(*roles)
	files, err := scaffold.Generate(scaffold.Config{ProviderName: *name, ModulePath: *module, Roles: roleList})
	if err != nil {
		fatal(err)
	}
	if *out == "" {
		fatal(fmt.Errorf("-out is required"))
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fatal(err)
	}
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		dest := filepath.Join(*out, filepath.FromSlash(path))
		if _, err := os.Stat(dest); err == nil && !*force {
			fatal(fmt.Errorf("refusing to overwrite %s (use -force)", dest))
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			fatal(err)
		}
		if err := os.WriteFile(dest, files[path], 0o644); err != nil {
			fatal(err)
		}
		fmt.Println(dest)
	}
}

func splitRoles(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "provider-scaffold: %v\n", err)
	os.Exit(1)
}
