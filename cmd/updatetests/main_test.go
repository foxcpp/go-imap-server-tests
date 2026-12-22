package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnalyzeSourceOrdinaryConstructor(t *testing.T) {
	src := `package imapclient_test

import (
	"testing"

	"github.com/emersion/go-imap/v2"
)

func TestFetch(t *testing.T) {
	client, server := newClientServerPair(t, imap.ConnStateSelected)
	_, _ = client, server
}
`

	cand, err := AnalyzeSource("fetch_test.go", []byte(src))
	if err != nil {
		t.Fatalf("AnalyzeSource() error = %v", err)
	}
	if cand == nil {
		t.Fatal("AnalyzeSource() = nil, want candidate")
	}
	if cand.Name != "fetch_test.go" {
		t.Errorf("Name = %q, want %q", cand.Name, "fetch_test.go")
	}
	if cand.PackageName != "imapclient_test" {
		t.Errorf("PackageName = %q, want %q", cand.PackageName, "imapclient_test")
	}
	if len(cand.Functions) != 1 {
		t.Fatalf("len(Functions) = %d, want 1", len(cand.Functions))
	}

	fn := cand.Functions[0]
	if fn.Name != "TestFetch" {
		t.Errorf("function name = %q, want %q", fn.Name, "TestFetch")
	}
	if len(fn.Calls) != 1 {
		t.Fatalf("len(Calls) = %d, want 1", len(fn.Calls))
	}

	call := fn.Calls[0]
	if call.Constructor != constructorPair {
		t.Errorf("Constructor = %q, want %q", call.Constructor, constructorPair)
	}
	if call.Kind != ConstructorOrdinary {
		t.Errorf("Kind = %v, want ConstructorOrdinary", call.Kind)
	}
	if call.StateExpr != "imap.ConnStateSelected" {
		t.Errorf("StateExpr = %q, want %q", call.StateExpr, "imap.ConnStateSelected")
	}
	if call.OptionsExpr != "" {
		t.Errorf("OptionsExpr = %q, want empty", call.OptionsExpr)
	}
	if call.Options != nil {
		t.Error("Options AST node is non-nil, want nil")
	}
	if call.Position.Filename != "fetch_test.go" {
		t.Errorf("Position.Filename = %q, want %q", call.Position.Filename, "fetch_test.go")
	}
	if call.Position.Line != 10 {
		t.Errorf("Position.Line = %d, want 10", call.Position.Line)
	}
}

func TestAnalyzeSourceOptionsConstructor(t *testing.T) {
	src := `package imapclient_test

import (
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

func TestClient_Notify(t *testing.T) {
	options := &imapclient.Options{}
	client, server := newClientServerPairWithOptions(t, imap.ConnStateSelected, options)
	_, _ = client, server
}
`

	cand, err := AnalyzeSource("notify_test.go", []byte(src))
	if err != nil {
		t.Fatalf("AnalyzeSource() error = %v", err)
	}
	if cand == nil {
		t.Fatal("AnalyzeSource() = nil, want candidate")
	}
	if len(cand.Functions) != 1 || len(cand.Functions[0].Calls) != 1 {
		t.Fatalf("Functions = %+v, want one function with one call", cand.Functions)
	}

	call := cand.Functions[0].Calls[0]
	if call.Constructor != constructorPairWithOptions {
		t.Errorf("Constructor = %q, want %q", call.Constructor, constructorPairWithOptions)
	}
	if call.Kind != ConstructorWithOptions {
		t.Errorf("Kind = %v, want ConstructorWithOptions", call.Kind)
	}
	if call.StateExpr != "imap.ConnStateSelected" {
		t.Errorf("StateExpr = %q, want %q", call.StateExpr, "imap.ConnStateSelected")
	}
	if call.OptionsExpr != "options" {
		t.Errorf("OptionsExpr = %q, want %q", call.OptionsExpr, "options")
	}
	if call.Options == nil {
		t.Error("Options AST node is nil, want non-nil")
	}
}

func TestAnalyzeSourceIneligibleFile(t *testing.T) {
	src := `package imapclient_test

import "testing"

func newMemClientServerPair(t *testing.T) {
	_ = t
}

func TestUnrelated(t *testing.T) {
	newMemClientServerPair(t)
}
`

	cand, err := AnalyzeSource("unrelated_test.go", []byte(src))
	if err != nil {
		t.Fatalf("AnalyzeSource() error = %v", err)
	}
	if cand != nil {
		t.Fatalf("AnalyzeSource() = %+v, want nil for ineligible file", cand)
	}
}

func TestAnalyzeSourceUnsupportedPatterns(t *testing.T) {
	tests := []struct {
		name      string
		src       string
		wantParts []string
	}{
		{
			name: "ordinary wrong argument count",
			src: `package imapclient_test

func TestBad(t *testing.T) {
	client, server := newClientServerPair(t, nil, nil)
	_, _ = client, server
}
`,
			wantParts: []string{"bad_test.go", "TestBad", constructorPair, "expected 2 arguments", "got 3"},
		},
		{
			name: "options-aware wrong argument count",
			src: `package imapclient_test

func TestBadOptions(t *testing.T) {
	client, server := newClientServerPairWithOptions(t, nil)
	_, _ = client, server
}
`,
			wantParts: []string{"bad_test.go", "TestBadOptions", constructorPairWithOptions, "expected 3 arguments", "got 2"},
		},
		{
			name: "variadic constructor call",
			src: `package imapclient_test

func TestVariadic(t *testing.T, args []any) {
	client, server := newClientServerPair(args...)
	_, _ = client, server
}
`,
			wantParts: []string{"bad_test.go", "TestVariadic", constructorPair, "spread"},
		},
		{
			name: "constructor used as value",
			src: `package imapclient_test

func TestValue(t *testing.T) {
	constructor := newClientServerPair
	_ = constructor
}
`,
			wantParts: []string{"bad_test.go", "TestValue", constructorPair, "referenced as a value"},
		},
		{
			name: "qualified constructor call",
			src: `package imapclient_test

import "example.com/fake"

func TestQualified(t *testing.T) {
	client, server := fake.newClientServerPair(t, nil)
	_, _ = client, server
}
`,
			wantParts: []string{"bad_test.go", "TestQualified", constructorPair, "qualified"},
		},
		{
			name: "constructor call outside function",
			src: `package imapclient_test

var pair = newClientServerPair(nil, nil)
`,
			wantParts: []string{"bad_test.go", constructorPair, "outside a function"},
		},
		{
			name: "constructor reference in function signature",
			src: `package imapclient_test

func TestSignature(newClientServerPair func(*testing.T)) {}
`,
			wantParts: []string{"bad_test.go", constructorPair, "signature"},
		},
		{
			name: "constructor reference in function result",
			src: `package imapclient_test

func TestSignature() newClientServerPair {
	return nil
}
`,
			wantParts: []string{"bad_test.go", constructorPair, "signature"},
		},
		{
			name: "constructor reference in method receiver",
			src: `package imapclient_test

func (newClientServerPair) TestSignature() {}
`,
			wantParts: []string{"bad_test.go", constructorPair, "signature"},
		},
		{
			name: "malformed wrapper definition",
			src: `package imapclient_test

func newClientServerPair(t *testing.T, initialState imap.ConnState) (*imapclient.Client, io.Closer) {
	return newClientServerPairWithOptions(t, initialState)
}
`,
			wantParts: []string{"bad_test.go", "newClientServerPair", "expected 3 arguments", "got 2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cand, err := AnalyzeSource("bad_test.go", []byte(tt.src))
			if err == nil {
				t.Fatalf("AnalyzeSource() = %+v, nil; want error", cand)
			}
			if cand != nil {
				t.Errorf("AnalyzeSource() returned partial candidate %+v", cand)
			}
			for _, part := range tt.wantParts {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not contain %q", err.Error(), part)
				}
			}
		})
	}
}

func TestAnalyzeSourceNonWrapperNamedFunctionIsAnalyzed(t *testing.T) {
	src := `package imapclient_test

func newClientServerPairWithOptions(t *testing.T, state imap.ConnState, options *imapclient.Options) {
	client, server := newClientServerPair(t, state)
	_, _ = client, server
}
`

	cand, err := AnalyzeSource("same_name_test.go", []byte(src))
	if err != nil {
		t.Fatalf("AnalyzeSource() error = %v", err)
	}
	if cand == nil || len(cand.Functions) != 1 {
		t.Fatalf("AnalyzeSource() = %+v, want one candidate function", cand)
	}
	if cand.Functions[0].Name != constructorPairWithOptions {
		t.Errorf("function name = %q, want %q", cand.Functions[0].Name, constructorPairWithOptions)
	}
}

func TestAnalyzeSourceRecognizedWrapperDefinition(t *testing.T) {
	src := `package imapclient_test

func newClientServerPair(t *testing.T, initialState imap.ConnState) (*imapclient.Client, io.Closer) {
	return newClientServerPairWithOptions(t, initialState, nil)
}
`

	cand, err := AnalyzeSource("wrapper_test.go", []byte(src))
	if err != nil {
		t.Fatalf("AnalyzeSource() error = %v", err)
	}
	if cand != nil {
		t.Fatalf("AnalyzeSource() = %+v, want nil for only wrapper definition", cand)
	}
}

func TestSelectCandidatesSortsAndExcludesIneligible(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "z_test.go", ordinaryFixture("TestZ"))
	writeTempFile(t, dir, "skip_test.go", `package imapclient_test

import "testing"

func TestSkip(t *testing.T) {}
`)
	writeTempFile(t, dir, "a_test.go", ordinaryFixture("TestA"))

	pkg := SourcePackage{
		ImportPath: "example.com/upstream",
		Dir:        dir,
		Files: []SourceFile{
			{Name: "z_test.go", Path: filepath.Join(dir, "z_test.go")},
			{Name: "skip_test.go", Path: filepath.Join(dir, "skip_test.go")},
			{Name: "a_test.go", Path: filepath.Join(dir, "a_test.go")},
		},
	}

	cands, err := SelectCandidates(pkg)
	if err != nil {
		t.Fatalf("SelectCandidates() error = %v", err)
	}
	if len(cands) != 2 {
		t.Fatalf("len(candidates) = %d, want 2", len(cands))
	}
	if cands[0].Name != "a_test.go" || cands[1].Name != "z_test.go" {
		t.Errorf("candidate names = [%q, %q], want [a_test.go z_test.go]", cands[0].Name, cands[1].Name)
	}
	if cands[0].Functions[0].Name != "TestA" {
		t.Errorf("first candidate function = %q, want TestA", cands[0].Functions[0].Name)
	}
	if cands[1].Functions[0].Name != "TestZ" {
		t.Errorf("second candidate function = %q, want TestZ", cands[1].Functions[0].Name)
	}
}

func TestSelectCandidatesNoPartialOutputOnError(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "good_test.go", ordinaryFixture("TestGood"))
	writeTempFile(t, dir, "bad_test.go", `package imapclient_test

func TestBad(t *testing.T) {
	client, server := newClientServerPair(t)
	_, _ = client, server
}
`)

	pkg := SourcePackage{
		ImportPath: "example.com/upstream",
		Dir:        dir,
		Files: []SourceFile{
			{Name: "good_test.go", Path: filepath.Join(dir, "good_test.go")},
			{Name: "bad_test.go", Path: filepath.Join(dir, "bad_test.go")},
		},
	}

	cands, err := SelectCandidates(pkg)
	if err == nil {
		t.Fatalf("SelectCandidates() = %+v, nil; want error", cands)
	}
	if cands != nil {
		t.Errorf("SelectCandidates() returned partial candidates: %+v", cands)
	}
	for _, part := range []string{"bad_test.go", "TestBad", constructorPair, "expected 2 arguments"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not contain %q", err.Error(), part)
		}
	}
}

func TestDiscoverUpstreamSelection(t *testing.T) {
	src, err := DiscoverUpstream()
	if err != nil {
		t.Fatalf("DiscoverUpstream() error = %v", err)
	}
	if src.ImportPath != upstreamImportPath {
		t.Errorf("ImportPath = %q, want %q", src.ImportPath, upstreamImportPath)
	}
	if src.ModulePath != "github.com/emersion/go-imap/v2" {
		t.Errorf("ModulePath = %q, want github.com/emersion/go-imap/v2", src.ModulePath)
	}
	if src.ModuleVersion == "" {
		t.Error("ModuleVersion is empty")
	}
	if wantVersion := upstreamModuleVersion(t); src.ModuleVersion != wantVersion {
		t.Errorf("ModuleVersion = %q, want %q", src.ModuleVersion, wantVersion)
	}
	if src.Dir == "" {
		t.Fatal("Dir is empty")
	}
	if len(src.Files) == 0 {
		t.Fatal("Files is empty")
	}
	for i := 1; i < len(src.Files); i++ {
		if src.Files[i-1].Name >= src.Files[i].Name {
			t.Fatalf("Files not sorted: %q >= %q", src.Files[i-1].Name, src.Files[i].Name)
		}
	}
	if hasSourceFile(src.Files, "client.go") {
		t.Error("Files contains non-test source client.go")
	}
	if !hasSourceFile(src.Files, "client_test.go") {
		t.Error("Files does not contain client_test.go")
	}

	cands, err := SelectCandidates(*src)
	if err != nil {
		t.Fatalf("SelectCandidates() error = %v", err)
	}
	wantNames := []string{
		"acl_test.go",
		"append_test.go",
		"authenticate_test.go",
		"client_test.go",
		"connection_test.go",
		"create_test.go",
		"expunge_test.go",
		"fetch_test.go",
		"idle_test.go",
		"list_test.go",
		"notify_test.go",
		"search_test.go",
		"select_test.go",
		"status_test.go",
		"store_test.go",
	}
	if len(cands) != len(wantNames) {
		t.Fatalf("len(candidates) = %d, want %d", len(cands), len(wantNames))
	}
	for i, want := range wantNames {
		if cands[i].Name != want {
			t.Errorf("candidate[%d].Name = %q, want %q", i, cands[i].Name, want)
		}
	}

	clientCandidate := findCandidate(t, cands, "client_test.go")
	if findCandidateFunction(clientCandidate, constructorPair) != nil {
		t.Error("constructor wrapper definition was reported as a candidate function")
	}
	login := findCandidateFunction(clientCandidate, "TestLogin")
	if login == nil {
		t.Fatal("TestLogin not found in client_test.go")
	}
	if len(login.Calls) != 1 || login.Calls[0].Kind != ConstructorOrdinary ||
		login.Calls[0].StateExpr != "imap.ConnStateNotAuthenticated" {
		t.Errorf("TestLogin calls = %+v, want one ordinary call with NotAuthenticated state", login.Calls)
	}

	notify := findCandidate(t, cands, "notify_test.go")
	notifyCall := findCandidateFunction(notify, "TestClient_Notify")
	if notifyCall == nil || len(notifyCall.Calls) != 1 {
		t.Fatalf("TestClient_Notify calls = %+v, want one call", notifyCall)
	}
	call := notifyCall.Calls[0]
	if call.Kind != ConstructorWithOptions || call.StateExpr != "imap.ConnStateSelected" || call.OptionsExpr != "options" {
		t.Errorf("TestClient_Notify call = %+v, want options-aware Selected with options", call)
	}
}

func upstreamModuleVersion(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Version}}", upstreamModulePath).CombinedOutput()
	if err != nil {
		t.Fatalf("go list -m %s: %v: %s", upstreamModulePath, err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out))
}

func ordinaryFixture(testName string) string {
	return "package imapclient_test\n\n" +
		"func " + testName + "(t *testing.T) {\n" +
		"\tclient, server := newClientServerPair(t, imap.ConnStateAuthenticated)\n" +
		"\t_, _ = client, server\n" +
		"}\n"
}

func writeTempFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func hasSourceFile(files []SourceFile, name string) bool {
	for _, file := range files {
		if file.Name == name {
			return true
		}
	}
	return false
}

func findCandidate(t *testing.T, candidates []CandidateFile, name string) *CandidateFile {
	t.Helper()
	for i := range candidates {
		if candidates[i].Name == name {
			return &candidates[i]
		}
	}
	t.Fatalf("candidate %s not found", name)
	return nil
}

func findCandidateFunction(candidate *CandidateFile, name string) *CandidateFunction {
	for i := range candidate.Functions {
		if candidate.Functions[i].Name == name {
			return &candidate.Functions[i]
		}
	}
	return nil
}
