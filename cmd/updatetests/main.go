// Command updatetests extracts reusable upstream imapclient tests.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	upstreamModulePath         = "github.com/emersion/go-imap/v2"
	upstreamImportPath         = "github.com/emersion/go-imap/v2/imapclient"
	constructorPair            = "newClientServerPair"
	constructorPairWithOptions = "newClientServerPairWithOptions"
)

// ConstructorKind identifies a supported upstream pair-constructor form.
type ConstructorKind int

const (
	// ConstructorOrdinary is newClientServerPair(t, state).
	ConstructorOrdinary ConstructorKind = iota + 1
	// ConstructorWithOptions is newClientServerPairWithOptions(t, state, options).
	ConstructorWithOptions
)

// SourceFile is one Go test file in a resolved package.
type SourceFile struct {
	Name string
	Path string
}

// SourcePackage is a module-resolved package with its test source files.
type SourcePackage struct {
	ImportPath    string
	ModulePath    string
	ModuleVersion string
	Dir           string
	Files         []SourceFile
}

// CallPosition identifies the source location of a constructor call.
type CallPosition struct {
	Filename string
	Line     int
}

// ConstructorCall describes one supported pair-constructor call.
type ConstructorCall struct {
	Constructor string
	Kind        ConstructorKind
	StateExpr   string
	OptionsExpr string
	// Options is the options argument AST for ConstructorWithOptions; nil for
	// ConstructorOrdinary.
	Options  ast.Expr
	Position CallPosition
}

// CandidateFunction is a function containing supported constructor calls.
type CandidateFunction struct {
	Name  string
	Calls []ConstructorCall
}

// CandidateFile is an upstream test file eligible for extraction.
type CandidateFile struct {
	Name        string
	PackageName string
	Functions   []CandidateFunction
}

// DiscoverUpstream resolves the pinned upstream imapclient package and its
// test files through the Go module system.
func DiscoverUpstream() (*SourcePackage, error) {
	cmd := exec.Command("go", "list", "-json", upstreamImportPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list %s: %w: %s", upstreamImportPath, err, strings.TrimSpace(stderr.String()))
	}

	var pkg struct {
		Dir          string
		ImportPath   string
		TestGoFiles  []string
		XTestGoFiles []string
		Module       struct {
			Path    string
			Version string
		}
	}
	if err := json.Unmarshal(stdout.Bytes(), &pkg); err != nil {
		return nil, fmt.Errorf("decode go list output: %w", err)
	}
	if pkg.Module.Path != upstreamModulePath {
		return nil, fmt.Errorf("resolved package %s belongs to module %q, want %q", pkg.ImportPath, pkg.Module.Path, upstreamModulePath)
	}
	if pkg.Dir == "" {
		return nil, fmt.Errorf("go list %s returned no package directory", upstreamImportPath)
	}

	names := append([]string{}, pkg.XTestGoFiles...)
	names = append(names, pkg.TestGoFiles...)
	sort.Strings(names)

	seen := make(map[string]bool, len(names))
	files := make([]SourceFile, 0, len(names))
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		files = append(files, SourceFile{
			Name: name,
			Path: filepath.Join(pkg.Dir, name),
		})
	}

	return &SourcePackage{
		ImportPath:    pkg.ImportPath,
		ModulePath:    pkg.Module.Path,
		ModuleVersion: pkg.Module.Version,
		Dir:           pkg.Dir,
		Files:         files,
	}, nil
}

// SelectCandidates analyzes package test files in deterministic name order.
// Ineligible files are omitted. Any unsupported constructor pattern returns an
// error and no partial candidate list.
func SelectCandidates(pkg SourcePackage) ([]CandidateFile, error) {
	files := append([]SourceFile(nil), pkg.Files...)
	sort.Slice(files, func(i, j int) bool {
		if files[i].Name != files[j].Name {
			return files[i].Name < files[j].Name
		}
		return files[i].Path < files[j].Path
	})

	var candidates []CandidateFile
	for _, file := range files {
		path := file.Path
		if path == "" {
			path = filepath.Join(pkg.Dir, file.Name)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		cand, err := AnalyzeSource(file.Name, data)
		if err != nil {
			return nil, err
		}
		if cand != nil {
			candidates = append(candidates, *cand)
		}
	}

	return candidates, nil
}

// AnalyzeSource parses one source file and reports its supported constructor
// calls. It returns nil, nil when the file has no supported pair-constructor
// call. Unsupported or ambiguous constructor patterns return an error.
func AnalyzeSource(name string, src []byte) (*CandidateFile, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", name, err)
	}

	cand := &CandidateFile{
		Name:        name,
		PackageName: file.Name.Name,
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if err := checkFuncSignature(fset, d); err != nil {
				return nil, err
			}
			if err := checkFuncBody(fset, d, cand); err != nil {
				return nil, err
			}
		case *ast.GenDecl:
			if err := checkConstructorReference(fset, d, "outside a function"); err != nil {
				return nil, err
			}
		}
	}

	if len(cand.Functions) == 0 {
		return nil, nil
	}
	return cand, nil
}

func checkFuncSignature(fset *token.FileSet, decl *ast.FuncDecl) error {
	if decl.Recv != nil {
		if err := checkConstructorReference(fset, decl.Recv, "in function signature"); err != nil {
			return err
		}
	}
	if decl.Type != nil {
		if err := checkConstructorReference(fset, decl.Type, "in function signature"); err != nil {
			return err
		}
	}
	return nil
}

func checkFuncBody(fset *token.FileSet, decl *ast.FuncDecl, cand *CandidateFile) error {
	if decl.Body == nil || isRecognizedWrapperDefinition(fset, decl) {
		return nil
	}
	calls, err := analyzeFunction(fset, decl)
	if err != nil {
		return err
	}
	if len(calls) > 0 {
		cand.Functions = append(cand.Functions, CandidateFunction{
			Name:  decl.Name.Name,
			Calls: calls,
		})
	}
	return nil
}

// isRecognizedWrapperDefinition reports whether decl is the upstream helper
// definition newClientServerPair that simply forwards to
// newClientServerPairWithOptions with nil options.
func isRecognizedWrapperDefinition(fset *token.FileSet, decl *ast.FuncDecl) bool {
	if decl.Recv != nil || decl.Body == nil || decl.Name.Name != constructorPair {
		return false
	}
	if len(decl.Body.List) != 1 {
		return false
	}
	ret, ok := decl.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	call, ok := ret.Results[0].(*ast.CallExpr)
	if !ok || call.Ellipsis.IsValid() || len(call.Args) != 3 {
		return false
	}
	id, ok := call.Fun.(*ast.Ident)
	if !ok || id.Name != constructorPairWithOptions {
		return false
	}
	if nilID, ok := call.Args[2].(*ast.Ident); !ok || nilID.Name != "nil" {
		return false
	}

	paramNames := firstParamNames(decl.Type.Params, 2)
	if len(paramNames) != 2 {
		return false
	}
	first, ok := call.Args[0].(*ast.Ident)
	if !ok || first.Name != paramNames[0] {
		return false
	}
	second, ok := call.Args[1].(*ast.Ident)
	return ok && second.Name == paramNames[1]
}

func firstParamNames(params *ast.FieldList, limit int) []string {
	if params == nil {
		return nil
	}
	var names []string
	for _, field := range params.List {
		for _, name := range field.Names {
			names = append(names, name.Name)
			if len(names) == limit {
				return names
			}
		}
	}
	return names
}

func analyzeFunction(fset *token.FileSet, decl *ast.FuncDecl) ([]ConstructorCall, error) {
	parents := parentMap(decl.Body)
	var (
		calls []ConstructorCall
		err   error
	)

	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if err != nil {
			return false
		}
		parent := parents[n]

		switch n := n.(type) {
		case *ast.CallExpr:
			if id, ok := n.Fun.(*ast.Ident); ok && isConstructorName(id.Name) {
				call, callErr := parseConstructorCall(fset, decl.Name.Name, id.Name, n)
				if callErr != nil {
					err = callErr
					return false
				}
				calls = append(calls, call)
				return true
			}
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok && isConstructorName(sel.Sel.Name) {
				pos := fset.Position(n.Pos())
				err = fmt.Errorf("%s:%d: in %s: qualified call to %s is unsupported; use a direct call",
					pos.Filename, pos.Line, decl.Name.Name, sel.Sel.Name)
				return false
			}

		case *ast.SelectorExpr:
			if isConstructorName(n.Sel.Name) {
				pos := fset.Position(n.Pos())
				err = fmt.Errorf("%s:%d: in %s: qualified reference to %s is unsupported; use a direct call",
					pos.Filename, pos.Line, decl.Name.Name, n.Sel.Name)
				return false
			}

		case *ast.Ident:
			if !isConstructorName(n.Name) {
				return true
			}
			if call, ok := parent.(*ast.CallExpr); ok && call.Fun == n {
				return true
			}
			if sel, ok := parent.(*ast.SelectorExpr); ok && sel.Sel == n {
				return true
			}
			pos := fset.Position(n.Pos())
			err = fmt.Errorf("%s:%d: in %s: %s is referenced as a value; only direct calls are supported",
				pos.Filename, pos.Line, decl.Name.Name, n.Name)
			return false
		}

		return true
	})

	if err != nil {
		return nil, err
	}
	return calls, nil
}

func parseConstructorCall(
	fset *token.FileSet,
	funcName, constructor string,
	call *ast.CallExpr,
) (ConstructorCall, error) {
	pos := fset.Position(call.Pos())
	where := fmt.Sprintf("%s:%d: in %s", pos.Filename, pos.Line, funcName)

	if call.Ellipsis.IsValid() {
		return ConstructorCall{}, fmt.Errorf("%s: %s spread arguments are unsupported", where, constructor)
	}

	var (
		kind      ConstructorKind
		wantArgs  int
		hasOption bool
	)
	switch constructor {
	case constructorPair:
		kind, wantArgs = ConstructorOrdinary, 2
	case constructorPairWithOptions:
		kind, wantArgs, hasOption = ConstructorWithOptions, 3, true
	default:
		return ConstructorCall{}, fmt.Errorf("%s: unknown pair constructor %s", where, constructor)
	}
	if len(call.Args) != wantArgs {
		return ConstructorCall{}, fmt.Errorf("%s: %s call expected %d arguments, got %d",
			where, constructor, wantArgs, len(call.Args))
	}

	stateExpr, err := exprString(fset, call.Args[1])
	if err != nil {
		return ConstructorCall{}, fmt.Errorf("%s: format %s state argument: %w", where, constructor, err)
	}

	result := ConstructorCall{
		Constructor: constructor,
		Kind:        kind,
		StateExpr:   stateExpr,
		Position: CallPosition{
			Filename: pos.Filename,
			Line:     pos.Line,
		},
	}

	if hasOption {
		result.Options = call.Args[2]
		result.OptionsExpr, err = exprString(fset, call.Args[2])
		if err != nil {
			return ConstructorCall{}, fmt.Errorf("%s: format %s options argument: %w", where, constructor, err)
		}
	}

	return result, nil
}

func checkConstructorReference(fset *token.FileSet, node ast.Node, context string) error {
	var err error
	ast.Inspect(node, func(n ast.Node) bool {
		if err != nil {
			return false
		}
		id, ok := n.(*ast.Ident)
		if !ok || !isConstructorName(id.Name) {
			return true
		}
		pos := fset.Position(id.Pos())
		err = fmt.Errorf("%s:%d: unsupported use of %s %s", pos.Filename, pos.Line, id.Name, context)
		return false
	})
	return err
}

func parentMap(root ast.Node) map[ast.Node]ast.Node {
	parents := make(map[ast.Node]ast.Node)
	var stack []ast.Node
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if len(stack) > 0 {
			parents[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		return true
	})
	return parents
}

func exprString(fset *token.FileSet, expr ast.Expr) (string, error) {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, expr); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func isConstructorName(name string) bool {
	return name == constructorPair || name == constructorPairWithOptions
}

func run() error {
	src, err := DiscoverUpstream()
	if err != nil {
		return err
	}
	candidates, err := SelectCandidates(*src)
	if err != nil {
		return err
	}
	for _, cand := range candidates {
		if _, err := fmt.Println(cand.Name); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
