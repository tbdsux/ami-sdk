package lint

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"
)

var fix = flag.Bool("fix", false, "insert missing blank lines instead of reporting them")

const (
	maxCols      = 120 // a tab counts as 4
	maxFuncLines = 60
	maxNesting   = 3
)

// goFile is a parsed Go source file.
type goFile struct {
	path string // relative to the module root, for messages
	abs  string
	src  []byte
	fset *token.FileSet
	ast  *ast.File
	tf   *token.File
	test bool
}

// problem is one rule violation. insert is the byte offset where a blank line
// fixes it, or -1 when it needs a person.
type problem struct {
	line   int
	msg    string
	insert int
}

func TestLint(t *testing.T) {
	files := loadFiles(t)
	checks := []struct {
		name  string
		check func(*goFile) []problem
	}{
		{"blank lines", blankLines},
		{"function length", funcLength},
		{"nesting", nesting},
		{"line length", lineLength},
		{"doc comments", docComments},
		{"file layout", fileLayout},
	}

	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			for _, f := range files {
				report(t, f, c.check(f))
			}
		})
	}
}

// report fails the test for each problem, or with -fix inserts the blank lines that fix them.
func report(t *testing.T, f *goFile, problems []problem) {
	t.Helper()
	var inserts []int
	for _, p := range problems {
		if *fix && p.insert >= 0 {
			inserts = append(inserts, p.insert)
			continue
		}

		t.Errorf("%s:%d: %s", f.path, p.line, p.msg)
	}

	if len(inserts) == 0 {
		return
	}

	if err := insertBlankLines(f, inserts); err != nil {
		t.Fatal(err)
	}

	t.Logf("%s: inserted %d missing blank line(s)", f.path, len(inserts))
}

// insertBlankLines adds "\n" at each offset, which can't change what the code does.
func insertBlankLines(f *goFile, offsets []int) error {
	sort.Sort(sort.Reverse(sort.IntSlice(offsets)))
	out := f.src
	for _, off := range offsets {
		out = append(out[:off:off], append([]byte("\n"), out[off:]...)...)
	}

	return os.WriteFile(f.abs, out, 0o644)
}

// loadFiles parses every .go file in the module, skipping hidden and testdata directories.
func loadFiles(t *testing.T) []*goFile {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("module root not found: %v", err)
	}

	var files []*goFile
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		skip := d != nil && d.IsDir() && p != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata")
		if err != nil || skip {
			return cmpErr(err, filepath.SkipDir)
		}

		if d.IsDir() || !strings.HasSuffix(p, ".go") {
			return nil
		}

		f, err := parseFile(root, p)
		files = append(files, f)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

// cmpErr returns err if it's set, otherwise fallback.
func cmpErr(err, fallback error) error {
	if err != nil {
		return err
	}

	return fallback
}

func parseFile(root, abs string) (*goFile, error) {
	src, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, abs, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	rel, err := filepath.Rel(root, abs)
	return &goFile{
		path: filepath.ToSlash(rel),
		abs:  abs,
		src:  src,
		fset: fset,
		ast:  f,
		tf:   fset.File(f.Pos()),
		test: strings.HasSuffix(abs, "_test.go"),
	}, err
}

func (g *goFile) line(p token.Pos) int { return g.fset.Position(p).Line }

func (g *goFile) singleLine(n ast.Node) bool { return g.line(n.Pos()) == g.line(n.End()) }

// blankBetween reports whether any line strictly between from and to is blank.
func (g *goFile) blankBetween(from, to int) bool {
	for l := from + 1; l < to; l++ {
		start := g.tf.Offset(g.tf.LineStart(l))
		end := len(g.src)
		if l < g.tf.LineCount() {
			end = g.tf.Offset(g.tf.LineStart(l + 1))
		}

		if strings.TrimSpace(string(g.src[start:end])) == "" {
			return true
		}
	}

	return false
}

// blankLines checks the statement-cuddling rules in AGENTS.md.
func blankLines(g *goFile) []problem {
	var problems []problem
	for _, list := range stmtLists(g.ast) {
		for i := 1; i < len(list); i++ {
			if p, ok := g.cuddle(list, i); ok {
				problems = append(problems, p)
			}
		}
	}

	return problems
}

// stmtLists returns every statement list in f. Switch and select bodies are
// left out, because their case clauses stay together.
func stmtLists(f *ast.File) [][]ast.Stmt {
	var lists [][]ast.Stmt
	ast.Inspect(f, func(n ast.Node) bool {
		switch b := n.(type) {
		case *ast.BlockStmt:
			if !isClauses(b.List) {
				lists = append(lists, b.List)
			}
		case *ast.CaseClause:
			lists = append(lists, b.Body)
		case *ast.CommClause:
			lists = append(lists, b.Body)
		}

		return true
	})

	return lists
}

func isClauses(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}

	switch list[0].(type) {
	case *ast.CaseClause, *ast.CommClause:
		return true
	}

	return false
}

// cuddle reports a missing blank line between list[i-1] and list[i].
func (g *goFile) cuddle(list []ast.Stmt, i int) (problem, bool) {
	prev, next := list[i-1], list[i]
	pe, ns := g.line(prev.End()), g.line(next.Pos())
	if ns <= pe || g.blankBetween(pe, ns) {
		return problem{}, false
	}

	var msg string
	switch {
	case !g.singleLine(prev) && !checksResult(prev, next):
		msg = "add a blank line after the multi-line statement above"
	case g.singleLine(prev) && isBlock(next) && !uses(next, g.assignedAbove(list, i)):
		msg = "add a blank line before this block"
	default:
		return problem{}, false
	}

	return problem{line: ns, msg: msg, insert: g.tf.Offset(g.tf.LineStart(pe + 1))}, true
}

// checksResult reports whether next is an if that checks what prev assigned,
// like err = f(...) followed by if err != nil.
func checksResult(prev, next ast.Stmt) bool {
	ifs, ok := next.(*ast.IfStmt)
	if !ok || !isAssign(prev) {
		return false
	}

	names := assigned(prev)
	return (ifs.Init != nil && uses(ifs.Init, names)) || uses(ifs.Cond, names)
}

// assignedAbove returns the variables assigned by the run of single-line
// assignments directly above list[i].
func (g *goFile) assignedAbove(list []ast.Stmt, i int) map[string]bool {
	names := map[string]bool{}
	for j := i - 1; j >= 0; j-- {
		s := list[j]
		gap := j < i-1 && g.blankBetween(g.line(s.End()), g.line(list[j+1].Pos()))
		if !isAssign(s) || !g.singleLine(s) || gap {
			break
		}

		maps.Copy(names, assigned(s))
	}

	return names
}

func isBlock(s ast.Stmt) bool {
	switch s.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt,
		*ast.TypeSwitchStmt, *ast.SelectStmt, *ast.BlockStmt:
		return true
	}

	return false
}

func isAssign(s ast.Stmt) bool {
	switch s := s.(type) {
	case *ast.AssignStmt, *ast.IncDecStmt:
		return true
	case *ast.DeclStmt:
		g, ok := s.Decl.(*ast.GenDecl)
		return ok && g.Tok == token.VAR
	}

	return false
}

// assigned returns the variables s assigns or declares. x.f = v and x[i] = v count as assigning x.
func assigned(s ast.Stmt) map[string]bool {
	var exprs []ast.Expr
	switch s := s.(type) {
	case *ast.AssignStmt:
		exprs = s.Lhs
	case *ast.IncDecStmt:
		exprs = []ast.Expr{s.X}
	case *ast.DeclStmt:
		exprs = declNames(s)
	}

	names := map[string]bool{}
	for _, e := range exprs {
		if id := rootIdent(e); id != nil && id.Name != "_" {
			names[id.Name] = true
		}
	}

	return names
}

func declNames(s *ast.DeclStmt) []ast.Expr {
	g, ok := s.Decl.(*ast.GenDecl)
	if !ok {
		return nil
	}

	var names []ast.Expr
	for _, spec := range g.Specs {
		if vs, ok := spec.(*ast.ValueSpec); ok {
			for _, id := range vs.Names {
				names = append(names, id)
			}
		}
	}

	return names
}

func rootIdent(e ast.Expr) *ast.Ident {
	for {
		switch v := e.(type) {
		case *ast.Ident:
			return v
		case *ast.SelectorExpr:
			e = v.X
		case *ast.IndexExpr:
			e = v.X
		case *ast.StarExpr:
			e = v.X
		default:
			return nil
		}
	}
}

func uses(n ast.Node, names map[string]bool) bool {
	found := false
	ast.Inspect(n, func(c ast.Node) bool {
		if id, ok := c.(*ast.Ident); ok && names[id.Name] {
			found = true
		}

		return !found
	})

	return found
}

// funcLength checks every function stays within maxFuncLines. A test's case table doesn't count.
func funcLength(g *goFile) []problem {
	var problems []problem
	for _, d := range g.ast.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}

		n := g.line(fd.End()) - g.line(fd.Pos())
		if g.test {
			n -= g.caseTableLines(fd.Body)
		}

		if n > maxFuncLines {
			msg := fmt.Sprintf("%s is %d lines (limit %d); split it into named steps", fd.Name.Name, n, maxFuncLines)
			problems = append(problems, problem{line: g.line(fd.Pos()), msg: msg, insert: -1})
		}
	}

	return problems
}

// caseTableLines counts the lines of `cases := ...` tables in body.
func (g *goFile) caseTableLines(body *ast.BlockStmt) int {
	n := 0
	ast.Inspect(body, func(c ast.Node) bool {
		if as, ok := c.(*ast.AssignStmt); ok && isCasesTable(as) {
			n += g.line(as.End()) - g.line(as.Pos())
		}

		return true
	})

	return n
}

func isCasesTable(as *ast.AssignStmt) bool {
	if len(as.Lhs) != 1 {
		return false
	}

	id, ok := as.Lhs[0].(*ast.Ident)
	return ok && id.Name == "cases"
}

// nesting checks no function nests deeper than maxNesting.
func nesting(g *goFile) []problem {
	var problems []problem
	for _, d := range g.ast.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}

		if depth := nestingDepth(fd.Body); depth > maxNesting {
			msg := fmt.Sprintf("%s nests %d levels deep (limit %d); move the inner part into a named function",
				fd.Name.Name, depth, maxNesting)

			problems = append(problems, problem{line: g.line(fd.Pos()), msg: msg, insert: -1})
		}
	}

	return problems
}

// nestingDepth is the deepest chain of if, for, switch, select and closures inside n.
func nestingDepth(n ast.Node) int {
	deepest := 0
	ast.Inspect(n, func(c ast.Node) bool {
		if c == nil || c == n || !nests(c) {
			return true
		}

		deepest = max(deepest, levels(c))
		return false
	})

	return deepest
}

// levels is the depth n adds: one for itself plus the deepest nesting inside
// it. An else-if chain counts as one level.
func levels(n ast.Node) int {
	s, ok := n.(*ast.IfStmt)
	if !ok {
		return 1 + nestingDepth(n)
	}

	d := 1 + max(nestingDepth(s.Body), nestingDepth(s.Cond))
	if s.Init != nil {
		d = max(d, 1+nestingDepth(s.Init))
	}

	switch e := s.Else.(type) {
	case *ast.IfStmt:
		d = max(d, levels(e))
	case *ast.BlockStmt:
		d = max(d, 1+nestingDepth(e))
	}

	return d
}

func nests(n ast.Node) bool {
	switch n.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt,
		*ast.TypeSwitchStmt, *ast.SelectStmt, *ast.FuncLit:
		return true
	}

	return false
}

// lineLength checks lines stay within maxCols. A test may keep a fixture
// string (a raw string literal) on one long line.
func lineLength(g *goFile) []problem {
	var problems []problem
	for i, l := range strings.Split(string(g.src), "\n") {
		cols := utf8.RuneCountInString(strings.ReplaceAll(l, "\t", "    "))
		if cols <= maxCols || (g.test && strings.Contains(l, "`")) {
			continue
		}

		msg := fmt.Sprintf("line is %d columns (limit %d); put one field or argument per line", cols, maxCols)
		problems = append(problems, problem{line: i + 1, msg: msg, insert: -1})
	}

	return problems
}

// docComments checks every exported func, method and type outside tests has a doc comment.
func docComments(g *goFile) []problem {
	if g.test {
		return nil
	}

	var problems []problem
	for _, d := range g.ast.Decls {
		for _, name := range undocumented(d) {
			msg := fmt.Sprintf("exported %s has no doc comment", name.Name)
			problems = append(problems, problem{line: g.line(name.Pos()), msg: msg, insert: -1})
		}
	}

	return problems
}

func undocumented(d ast.Decl) []*ast.Ident {
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Name.IsExported() && d.Doc == nil {
			return []*ast.Ident{d.Name}
		}
	case *ast.GenDecl:
		var names []*ast.Ident
		for _, s := range d.Specs {
			if ts, ok := s.(*ast.TypeSpec); ok && ts.Name.IsExported() && d.Doc == nil && ts.Doc == nil {
				names = append(names, ts.Name)
			}
		}

		return names
	}

	return nil
}

// layout maps each capability method to the file it belongs in. "" means the
// file named after the package, e.g. exa/exa.go.
var layout = map[string]string{
	"Search":         "",
	"Scrape":         "",
	"Answer":         "answer.go",
	"Research":       "research.go",
	"Crawl":          "crawl.go",
	"AnswerStream":   "stream.go",
	"ResearchStream": "stream.go",
}

// fileLayout checks each provider's Client methods live in the documented files.
func fileLayout(g *goFile) []problem {
	dir := path.Dir(g.path)
	if g.test || dir == "." || strings.HasPrefix(dir, "internal") {
		return nil
	}

	var problems []problem
	for _, d := range g.ast.Decls {
		fd, ok := d.(*ast.FuncDecl)
		want, known := "", false
		if ok && isClientMethod(fd) {
			want, known = layout[fd.Name.Name]
		}

		want = cmpStr(want, path.Base(dir)+".go")
		if known && path.Base(g.path) != want {
			msg := fmt.Sprintf("Client.%s belongs in %s/%s", fd.Name.Name, dir, want)
			problems = append(problems, problem{line: g.line(fd.Pos()), msg: msg, insert: -1})
		}
	}

	return problems
}

func cmpStr(s, fallback string) string {
	if s != "" {
		return s
	}

	return fallback
}

func isClientMethod(fd *ast.FuncDecl) bool {
	if fd.Recv == nil || len(fd.Recv.List) != 1 {
		return false
	}

	t := fd.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}

	id, ok := t.(*ast.Ident)
	return ok && id.Name == "Client"
}
