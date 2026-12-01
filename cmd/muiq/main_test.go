package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/checker"
	"github.com/MD-Mushfiqur123/muiq/internal/vm"
)

func writeTemp(t *testing.T, name, src string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunCLI(t *testing.T) {
	ok := writeTemp(t, "ok.muiq", "fn main() { print(42) }\n")
	dvi := writeTemp(t, "div.muiq", "fn main() { print(1 / 0) }\n")
	bad := writeTemp(t, "bad.muiq", "fn main() { let x: int = true }\n")
	parseErr := writeTemp(t, "parse.muiq", "fn main() { let x = }\n")

	if code := runCLI(nil); code != 1 {
		t.Errorf("no args: got %d, want 1", code)
	}
	if code := runCLI([]string{"bogus"}); code != 1 {
		t.Errorf("bogus: got %d, want 1", code)
	}
	if code := runCLI([]string{"run"}); code != 1 {
		t.Errorf("run no file: got %d, want 1", code)
	}
	if code := runCLI([]string{"check"}); code != 1 {
		t.Errorf("check no file: got %d, want 1", code)
	}
	if code := runCLI([]string{"run", ok, ok}); code != 1 {
		t.Errorf("run extra args: got %d, want 1", code)
	}

	out := captureStdout(t, func() {
		if code := runCLI([]string{"version"}); code != 0 {
			t.Errorf("version: got %d, want 0", code)
		}
	})
	if !strings.Contains(out, "muiq") {
		t.Errorf("version output: %q", out)
	}

	out = captureStdout(t, func() {
		if code := runCLI([]string{"run", ok}); code != 0 {
			t.Errorf("run ok: got %d, want 0", code)
		}
	})
	if !strings.Contains(out, "42") {
		t.Errorf("run output: %q", out)
	}

	if code := captureAll(t, func() { lastCode = runCLI([]string{"run", dvi}) }); code != 70 {
		t.Errorf("run div zero: got %d, want 70", code)
	}
	if code := captureAll(t, func() { lastCode = runCLI([]string{"run", bad}) }); code != 1 {
		t.Errorf("run type error: got %d, want 1", code)
	}
	if code := captureAll(t, func() { lastCode = runCLI([]string{"run", parseErr}) }); code != 1 {
		t.Errorf("run parse error: got %d, want 1", code)
	}

	out = captureStdout(t, func() {
		if code := runCLI([]string{"check", ok}); code != 0 {
			t.Errorf("check ok: got %d, want 0", code)
		}
	})
	if !strings.Contains(out, "ok") {
		t.Errorf("check output: %q", out)
	}
	if code := captureAll(t, func() { lastCode = runCLI([]string{"check", bad}) }); code != 1 {
		t.Errorf("check bad: got %d, want 1", code)
	}

	for _, sub := range []string{"lex", "parse", "disasm", "compile"} {
		code := captureAll(t, func() { lastCode = runCLI([]string{sub, ok}) })
		if code != 0 {
			t.Errorf("%s ok: got %d, want 0", sub, code)
		}
	}
	for _, sub := range []string{"parse", "disasm", "compile"} {
		code := captureAll(t, func() { lastCode = runCLI([]string{sub, parseErr}) })
		if code != 1 {
			t.Errorf("%s parse error: got %d, want 1", sub, code)
		}
	}
	if code := captureAll(t, func() { lastCode = runCLI([]string{"lex", parseErr}) }); code != 0 {
		t.Errorf("lex parse-error file should still lex: got %d", code)
	}
}

func TestRunCLIRepl(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "stdin")
	if err := os.WriteFile(p, []byte("1 + 1\nlet a = 5\nlet a = 6\n:reset\n:env\nfn f() {\nreturn 7\n}\nf()\nbogus !!!\n:quit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	old := os.Stdin
	os.Stdin = f
	code := captureAll(t, func() { lastCode = runCLI([]string{"repl"}) })
	os.Stdin = old
	if code != 0 {
		t.Errorf("repl: got %d, want 0", code)
	}
}

func captureAll(t *testing.T, fn func()) int {
	t.Helper()
	lastCode = -1
	oldOut, oldErr := os.Stdout, os.Stderr
	rOut, wOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	rErr, wErr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = wOut, wErr
	fn()
	wOut.Close()
	wErr.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	drain(rOut)
	drain(rErr)
	return lastCode
}

var lastCode int

func drain(r *os.File) {
	buf := make([]byte, 4096)
	for {
		if _, err := r.Read(buf); err != nil {
			break
		}
	}
}

func TestFrontEnd(t *testing.T) {
	prog, errs, ok := frontEnd("fn main() { print(1) }")
	if !ok || len(errs) != 0 || prog == nil || len(prog.Decls) != 1 {
		t.Fatalf("frontEnd failed: ok=%v errs=%v", ok, errs)
	}
	_, errs, ok = frontEnd("fn main() { let x = }")
	if ok || len(errs) == 0 {
		t.Fatalf("expected parse errors")
	}
}

func TestOpenBraces(t *testing.T) {
	cases := map[string]int{
		"fn main() {":       1,
		"{ { }":             1,
		"let x = 1":         0,
		"fn f() { fn g() {": 2,
		"} }":               -2,
	}
	for src, want := range cases {
		if got := openBraces(src); got != want {
			t.Errorf("openBraces(%q) = %d, want %d", src, got, want)
		}
	}
}

func TestStructMetas(t *testing.T) {
	ch := checker.New()
	prog, errs, ok := frontEnd("struct P { x: int, y: int }\nfn main() {}")
	if !ok || len(errs) != 0 {
		t.Fatalf("frontEnd: %v", errs)
	}
	ch.Check(prog)
	metas := structMetas(ch)
	m := metas["P"]
	if m == nil || m.Name != "P" || len(m.Names) != 2 {
		t.Fatalf("metas: %+v", metas)
	}
}

func TestReadSource(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.muiq")
	if err := os.WriteFile(p, []byte("print(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	if src := readSource(p); src != "print(1)" {
		t.Fatalf("readSource: %q", src)
	}
}

func TestReplStateRun(t *testing.T) {
	rs := newReplState()
	captureStdout(t, func() {
		rs.run("let a = 5\n")
		rs.run("a * 2\n")
	})
	if rs.checker == nil {
		t.Fatal("checker must persist")
	}
	if _, ok := rs.globals["a"]; !ok {
		t.Fatalf("global 'a' missing: %+v", rs.globals)
	}
	captured := captureStdout(t, func() {
		rs.run("syntax error here let = =")
	})
	_ = captured
	captureStdout(t, func() {
		rs.run(":env")
	})
}

func TestReplStateErrorsKeepSession(t *testing.T) {
	rs := newReplState()
	captureStdout(t, func() { rs.run("let x = 1\n") })
	captureStdout(t, func() { rs.run("let = \n") })
	captureStdout(t, func() { rs.run("x + 1\n") })
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	fn()
	w.Close()
	os.Stdout = old
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			sb.Write(buf[:n])
		}
		if err != nil {
			break
		}
	}
	return sb.String()
}

var _ = vm.NilValue

func TestLoadImportsCmd(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "util.muiq"), []byte("fn Loud(s: str) -> str { return s }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(dir, "main.muiq")
	if err := os.WriteFile(mainPath, []byte("import \"util\"\nfn main() { print(util.Loud(\"x\")) }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runCLI([]string{"run", mainPath}); code != 0 {
		t.Errorf("run with import: got %d, want 0", code)
	}
	if code := runCLI([]string{"check", mainPath}); code != 0 {
		t.Errorf("check with import: got %d, want 0", code)
	}

	missing := filepath.Join(dir, "ghost_main.muiq")
	if err := os.WriteFile(missing, []byte("import \"ghost\"\nfn main() { print(1) }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runCLI([]string{"check", missing}); code != 1 {
		t.Errorf("check missing module: got %d, want 1", code)
	}
	if code := runCLI([]string{"run", missing}); code != 1 {
		t.Errorf("run missing module: got %d, want 1", code)
	}
}
