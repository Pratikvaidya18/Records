// Command sizecheck reports Go files and functions over the size limits in the
// detangle plan (files > 800 lines, functions > 150 lines, init() > 50 lines),
// and the frontend .vue files over 500 lines. Report-only: exits 0 unless
// -strict is given. Allowlist/ratchet support comes with the CI hookup.
//
//	cd backend && go run ./tools/sizecheck [-root .] [-frontend ../frontend/src] [-strict]
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type item struct {
	n    int
	what string
}

func countLines(p string) int {
	b, err := os.ReadFile(p)
	if err != nil {
		return 0
	}
	return strings.Count(string(b), "\n") + 1
}

func main() {
	root := flag.String("root", ".", "Go module root (backend)")
	front := flag.String("frontend", "../frontend/src", "frontend src dir ('' to skip)")
	maxFile := flag.Int("max-file", 800, "max lines per Go file")
	maxFunc := flag.Int("max-func", 150, "max lines per function")
	maxInit := flag.Int("max-init", 50, "max lines per init()")
	maxVue := flag.Int("max-vue", 500, "max lines per .vue file")
	strict := flag.Bool("strict", false, "exit 1 when there are violations")
	flag.Parse()
	fs := token.NewFileSet()
	var files, funcs, inits, vues []item
	nFiles, nFuncs := 0, 0
	filepath.Walk(*root, func(p string, i os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if i.IsDir() && (i.Name() == "node_modules" || i.Name() == ".git" || i.Name() == "testdata") {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		nFiles++
		if n := countLines(p); n > *maxFile {
			files = append(files, item{n, p})
		}
		f, err := parser.ParseFile(fs, p, nil, 0)
		if err != nil {
			return nil
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			nFuncs++
			n := fs.Position(fd.End()).Line - fs.Position(fd.Pos()).Line + 1
			w := fmt.Sprintf("%s:%d %s", p, fs.Position(fd.Pos()).Line, fd.Name.Name)
			if fd.Name.Name == "init" && fd.Recv == nil {
				if n > *maxInit {
					inits = append(inits, item{n, w})
				}
				continue
			}
			if n > *maxFunc {
				funcs = append(funcs, item{n, w})
			}
		}
		return nil
	})
	nVue := 0
	if *front != "" {
		filepath.Walk(*front, func(p string, i os.FileInfo, err error) error {
			if err == nil && strings.HasSuffix(p, ".vue") {
				nVue++
				if n := countLines(p); n > *maxVue {
					vues = append(vues, item{n, p})
				}
			}
			return nil
		})
	}
	show := func(title string, limit int, xs []item) {
		sort.Slice(xs, func(a, b int) bool { return xs[a].n > xs[b].n })
		fmt.Printf("\n%s (limit %d): %d\n", title, limit, len(xs))
		for _, x := range xs {
			fmt.Printf("  %5d  %s\n", x.n, x.what)
		}
	}
	show("Go files over limit", *maxFile, files)
	show("Go functions over limit", *maxFunc, funcs)
	show("Go init() over limit", *maxInit, inits)
	show(".vue files over limit", *maxVue, vues)
	total := len(files) + len(funcs) + len(inits) + len(vues)
	fmt.Printf("\nsizecheck: %d Go files, %d functions, %d .vue files scanned; %d over limit (report-only=%v)\n", nFiles, nFuncs, nVue, total, !*strict)
	if *strict && total > 0 {
		os.Exit(1)
	}
}
