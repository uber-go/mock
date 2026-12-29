package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestFileParser_ParseFile(t *testing.T) {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "internal/tests/custom_package_name/greeter/greeter.go", nil, 0)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	p := fileParser{
		fileSet:            fs,
		imports:            make(map[string]importedPackage),
		importedInterfaces: newInterfaceCache(),
	}

	pkg, err := p.parseFile("", file)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	checkGreeterImports(t, p.imports)

	expectedName := "greeter"
	if pkg.Name != expectedName {
		t.Fatalf("Expected name to be %v but got %v", expectedName, pkg.Name)
	}

	expectedInterfaceName := "InputMaker"
	if pkg.Interfaces[0].Name != expectedInterfaceName {
		t.Fatalf("Expected interface name to be %v but got %v", expectedInterfaceName, pkg.Interfaces[0].Name)
	}
}

func TestFileParser_DotImports(t *testing.T) {
	const src = `package example
import (
	. "context"
	. "fmt"
)
type Local struct{}
type Selected interface { Call(Context) Local }
type Generic[Context any] interface { Call(Context) }
type Other interface { Write(Stringer) }
`
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "input.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := fileParser{
		fileSet:         fs,
		imports:         make(map[string]importedPackage),
		includeNamesSet: map[string]struct{}{"Selected": {}, "Generic": {}},
	}
	pkg, err := p.parseFile("example", file)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkg.DotImports) != 0 {
		t.Errorf("unexpected dot imports: %v", pkg.DotImports)
	}
	if got := len(pkg.Interfaces); got != 2 {
		t.Fatalf("got %d interfaces, want only Selected and Generic", got)
	}
	if got := pkg.Imports(); len(got) != 2 || !got["context"] || !got["example"] {
		t.Errorf("got imports %v, want context and example", got)
	}
	aliases := map[string]string{"context": "ctx", "example": "src"}
	method := pkg.Interfaces[0].Methods[0]
	if got := method.In[0].Type.String(aliases, "mocks"); got != "ctx.Context" {
		t.Errorf("got argument type %s, want ctx.Context", got)
	}
	if got := method.Out[0].Type.String(aliases, "mocks"); got != "src.Local" {
		t.Errorf("got result type %s, want src.Local", got)
	}
	generic := pkg.Interfaces[1].Methods[0]
	if got := generic.In[0].Type.String(aliases, "mocks"); got != "Context" {
		t.Errorf("got type parameter %s, want Context", got)
	}
}

func TestFileParser_EmbeddedDotImports(t *testing.T) {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "input.go", `package example
import . "io"
type Source interface { Reader; Aux }
`, 0)
	if err != nil {
		t.Fatal(err)
	}
	aux, err := parser.ParseFile(fs, "aux.go", `package example
import . "strings"
type Aux interface { Accept(*Reader) }
`, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := fileParser{
		fileSet:            fs,
		imports:            make(map[string]importedPackage),
		importedInterfaces: newInterfaceCache(),
		auxInterfaces:      newInterfaceCache(),
		auxFiles:           []*ast.File{aux},
	}
	p.addAuxInterfacesFromFile("example", aux)
	pkg, err := p.parseFile("example", file)
	if err != nil {
		t.Fatal(err)
	}
	methods := pkg.Interfaces[0].Methods
	if len(methods) != 2 {
		t.Fatalf("got %d methods, want Read and Accept", len(methods))
	}
	if got := methods[0].Name; got != "Read" {
		t.Errorf("got method %s, want Read", got)
	}
	aliases := map[string]string{"strings": "strings"}
	if got := methods[1].In[0].Type.String(aliases, "mocks"); got != "*strings.Reader" {
		t.Errorf("got argument type %s, want *strings.Reader", got)
	}
}

func TestFileParser_ParsePackage(t *testing.T) {
	fs := token.NewFileSet()
	_, err := parser.ParseFile(fs, "internal/tests/custom_package_name/greeter/greeter.go", nil, 0)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	p := fileParser{
		fileSet:            fs,
		imports:            make(map[string]importedPackage),
		importedInterfaces: newInterfaceCache(),
	}

	newP, err := p.parsePackage("go.uber.org/mock/mockgen/internal/tests/custom_package_name/greeter")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	checkGreeterImports(t, newP.imports)
}

func TestImportsOfFile(t *testing.T) {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "internal/tests/custom_package_name/greeter/greeter.go", nil, 0)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	imports, _ := importsOfFile(file)
	checkGreeterImports(t, imports)
}

func checkGreeterImports(t *testing.T, imports map[string]importedPackage) {
	// check that imports have stdlib package "fmt"
	if fmtPackage, ok := imports["fmt"]; !ok {
		t.Errorf("Expected imports to have key \"fmt\"")
	} else {
		expectedFmtPackage := "fmt"
		if fmtPackage.Path() != expectedFmtPackage {
			t.Errorf("Expected fmt key to have value %s but got %s", expectedFmtPackage, fmtPackage.Path())
		}
	}

	// check that imports have package named "validator"
	if validatorPackage, ok := imports["validator"]; !ok {
		t.Errorf("Expected imports to have key \"fmt\"")
	} else {
		expectedValidatorPackage := "go.uber.org/mock/mockgen/internal/tests/custom_package_name/validator"
		if validatorPackage.Path() != expectedValidatorPackage {
			t.Errorf("Expected validator key to have value %s but got %s", expectedValidatorPackage, validatorPackage.Path())
		}
	}

	// check that imports have package named "client"
	if clientPackage, ok := imports["client"]; !ok {
		t.Errorf("Expected imports to have key \"client\"")
	} else {
		expectedClientPackage := "go.uber.org/mock/mockgen/internal/tests/custom_package_name/client/v1"
		if clientPackage.Path() != expectedClientPackage {
			t.Errorf("Expected client key to have value %s but got %s", expectedClientPackage, clientPackage.Path())
		}
	}

	// check that imports don't have package named "v1"
	if _, ok := imports["v1"]; ok {
		t.Errorf("Expected import not to have key \"v1\"")
	}
}

func Benchmark_parseFile(b *testing.B) {
	source := "internal/tests/performance/big_interface/big_interface.go"
	for n := 0; n < b.N; n++ {
		sourceMode(source)
	}
}

func TestParseArrayWithConstLength(t *testing.T) {
	fs := token.NewFileSet()
	srcDir := "internal/tests/const_array_length/input.go"

	file, err := parser.ParseFile(fs, srcDir, nil, 0)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	p := fileParser{
		fileSet:            fs,
		imports:            make(map[string]importedPackage),
		importedInterfaces: newInterfaceCache(),
		auxInterfaces:      newInterfaceCache(),
		srcDir:             srcDir,
	}

	pkg, err := p.parseFile("", file)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	expects := []string{"[2]int", "[2]int", "[127]int", "[3]int", "[3]int", "[7]int"}
	for i, e := range expects {
		got := pkg.Interfaces[0].Methods[i].Out[0].Type.String(nil, "")
		if got != e {
			t.Fatalf("got %v; expected %v", got, e)
		}
	}
}

func TestParseFile_IncludeOnlyRequested(t *testing.T) {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "internal/tests/custom_package_name/greeter/greeter.go", nil, 0)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	p := fileParser{
		fileSet:            fs,
		imports:            make(map[string]importedPackage),
		importedInterfaces: newInterfaceCache(),
		// include только один интерфейс
		includeNamesSet: map[string]struct{}{"InputMaker": {}},
	}

	pkg, err := p.parseFile("", file)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if len(pkg.Interfaces) != 1 || pkg.Interfaces[0].Name != "InputMaker" {
		t.Fatalf("Expected only InputMaker, got %v", pkg.Interfaces)
	}
}

// When requested interface is missing, parser should ignore it (no error, no interfaces).
func TestParseFile_IncludeMissing_Ignored(t *testing.T) {
    fs := token.NewFileSet()
    file, err := parser.ParseFile(fs, "internal/tests/custom_package_name/greeter/greeter.go", nil, 0)
    if err != nil {
        t.Fatalf("Unexpected error: %v", err)
    }

    p := fileParser{
        fileSet:            fs,
        imports:            make(map[string]importedPackage),
        importedInterfaces: newInterfaceCache(),
        includeNamesSet:    map[string]struct{}{"DoesNotExist": {}},
    }

    pkg, err := p.parseFile("", file)
    if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(pkg.Interfaces) != 0 {
		t.Fatalf("Expected no interfaces, got %v", pkg.Interfaces)
	}
}

func TestParseFile_IncludeWithDuplicates_Dedupes(t *testing.T) {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "internal/tests/custom_package_name/greeter/greeter.go", nil, 0)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Эмулируем «случайно указали дубликаты» как это делает sourceMode (через позиционные аргументы)
	args := []string{"InputMaker", "InputMaker"} // дубликаты
	include := make(map[string]struct{})
	for _, a := range args {
		for _, name := range strings.Split(a, ",") {
			name = strings.TrimSpace(name)
			if name != "" {
				include[name] = struct{}{}
			}
		}
	}

	p := fileParser{
		fileSet:            fs,
		imports:            make(map[string]importedPackage),
		importedInterfaces: newInterfaceCache(),
		includeNamesSet:    include,
	}

	pkg, err := p.parseFile("", file)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if len(pkg.Interfaces) != 1 || pkg.Interfaces[0].Name != "InputMaker" {
		t.Fatalf("Expected only InputMaker once, got %v", pkg.Interfaces)
	}
}
