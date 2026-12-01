package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every background loop app.go starts must report metrics, or the stalled and
// failing loop alerts can't see it.
func TestEveryStartedLoopIsInstrumented(t *testing.T) {
	src, err := os.ReadFile("app.go")
	if err != nil {
		t.Fatal(err)
	}
	started := regexp.MustCompile(`(?m)^\s*go [^\n]*?\.(Run\w*)\(closerCtx`).FindAllStringSubmatch(string(src), -1)
	if len(started) < 19 {
		t.Fatalf("found only %d loops in app.go: is the pattern out of date?", len(started))
	}

	// Instrumented Run* methods, counted by name.
	instrumented := map[string]int{}
	files, err := filepath.Glob("../*/*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, f, body, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !strings.HasPrefix(fn.Name.Name, "Run") {
				continue
			}
			text := string(body[fset.Position(fn.Pos()).Offset:fset.Position(fn.End()).Offset])
			if strings.Contains(text, "metrics.NewLoop(") && strings.Contains(text, "loop.Run(") {
				instrumented[fn.Name.Name]++
			}
		}
	}
	want := map[string]int{}
	for _, m := range started {
		want[m[1]]++
	}
	for name, n := range want {
		if instrumented[name] < n {
			t.Errorf("app.go starts %d %s loop(s), but only %d report metrics (metrics.NewLoop and loop.Run)", n, name, instrumented[name])
		}
	}
}
