package goanalyzer

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"example.com/contract-tools/contract"
)

type analysis struct {
	fset  *token.FileSet
	info  *types.Info
	pkg   *types.Package
	files []*ast.File
	decls map[*types.Func]*ast.FuncDecl
}

func Analyze(dir string) (contract.Service, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return contract.Service{}, err
	}
	a, err := load(abs)
	if err != nil {
		return contract.Service{}, err
	}
	svc := contract.Service{
		Service:    filepath.Base(abs),
		Language:   "go",
		Provides:   []contract.Endpoint{},
		Calls:      []contract.Call{},
		Unresolved: []contract.Unresolved{},
	}
	handlers := map[*ast.FuncDecl]bool{}
	for _, f := range a.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if ep, handler, ok := a.endpoint(call); ok {
				svc.Provides = append(svc.Provides, ep)
				handlers[handler] = true
			}
			return true
		})
	}
	for _, fd := range a.funcDecls() {
		if handlers[fd] {
			continue
		}
		calls, unresolved := a.outgoing(fd)
		svc.Calls = append(svc.Calls, calls...)
		svc.Unresolved = append(svc.Unresolved, unresolved...)
	}
	return svc, nil
}

func load(dir string) (*analysis, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no Go files in %s", dir)
	}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	pkg, err := conf.Check(files[0].Name.Name, fset, files, info)
	if err != nil {
		return nil, err
	}
	a := &analysis{fset: fset, info: info, pkg: pkg, files: files, decls: map[*types.Func]*ast.FuncDecl{}}
	for _, fd := range a.funcDecls() {
		if fn, ok := info.Defs[fd.Name].(*types.Func); ok {
			a.decls[fn] = fd
		}
	}
	return a, nil
}

func (a *analysis) funcDecls() []*ast.FuncDecl {
	var out []*ast.FuncDecl
	for _, f := range a.files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				out = append(out, fd)
			}
		}
	}
	return out
}

func (a *analysis) endpoint(call *ast.CallExpr) (contract.Endpoint, *ast.FuncDecl, bool) {
	fn := a.funcOf(call.Fun)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "net/http" || (fn.Name() != "HandleFunc" && fn.Name() != "Handle") || len(call.Args) != 2 {
		return contract.Endpoint{}, nil, false
	}
	pattern, ok := a.constString(call.Args[0])
	if !ok {
		return contract.Endpoint{}, nil, false
	}
	method, path, found := strings.Cut(pattern, " ")
	if !found {
		method, path = "ANY", pattern
	}
	ep := contract.Endpoint{Method: method, Path: normalizePath(path), Source: a.pos(call)}
	handler := a.decls[a.funcOf(call.Args[1])]
	if handler == nil {
		return ep, nil, true
	}
	ast.Inspect(handler.Body, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok || len(c.Args) != 1 {
			return true
		}
		switch a.jsonMethod(c) {
		case "Encode":
			ep.Response = a.schema(a.info.TypeOf(c.Args[0]))
		case "Decode":
			ep.Request = a.schema(deref(a.info.TypeOf(c.Args[0])))
		}
		return true
	})
	return ep, handler, true
}

func (a *analysis) outgoing(fd *ast.FuncDecl) ([]contract.Call, []contract.Unresolved) {
	type request struct {
		call   *ast.CallExpr
		method string
		url    ast.Expr
	}
	var requests []request
	var decodes []*ast.CallExpr
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if method, url, ok := a.httpRequest(c); ok {
			requests = append(requests, request{c, method, url})
		}
		if m := a.jsonMethod(c); m == "Decode" || m == "Unmarshal" {
			decodes = append(decodes, c)
		}
		return true
	})
	var calls []contract.Call
	var unresolved []contract.Unresolved
	for i, r := range requests {
		base, path, reason := a.resolveURL(fd, r.url)
		if reason != "" {
			unresolved = append(unresolved, contract.Unresolved{Method: r.method, Reason: reason, Source: a.pos(r.call)})
			continue
		}
		call := contract.Call{Method: r.method, ConfigKey: base, Path: path, Source: a.pos(r.call)}
		next := token.Pos(fd.Body.End())
		if i+1 < len(requests) {
			next = requests[i+1].call.Pos()
		}
		for _, d := range decodes {
			if d.Pos() > r.call.Pos() && d.Pos() < next {
				call.Response = a.schema(deref(a.info.TypeOf(d.Args[len(d.Args)-1])))
				break
			}
		}
		calls = append(calls, call)
	}
	return calls, unresolved
}

func (a *analysis) httpRequest(c *ast.CallExpr) (string, ast.Expr, bool) {
	fn := a.funcOf(c.Fun)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "net/http" || fn.Signature().Recv() != nil {
		return "", nil, false
	}
	switch fn.Name() {
	case "NewRequestWithContext":
		m, _ := a.constString(c.Args[1])
		return m, c.Args[2], true
	case "NewRequest":
		m, _ := a.constString(c.Args[0])
		return m, c.Args[1], true
	case "Get":
		return "GET", c.Args[0], true
	case "Post":
		return "POST", c.Args[0], true
	}
	return "", nil, false
}

func (a *analysis) jsonMethod(c *ast.CallExpr) string {
	fn := a.funcOf(c.Fun)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "encoding/json" {
		return ""
	}
	return fn.Name()
}

type urlPart struct {
	literal   string
	configKey string
	parameter string
	dynamic   bool
}

func (a *analysis) resolveURL(fd *ast.FuncDecl, expr ast.Expr) (string, string, string) {
	parts := a.urlParts(fd, expr, 0)
	if len(parts) == 0 {
		return "", "", "empty URL expression"
	}
	head := parts[0]
	switch {
	case head.parameter != "":
		return "", "", fmt.Sprintf("base URL comes from parameter %q of %s", head.parameter, fd.Name.Name)
	case head.literal != "":
		return "", "", fmt.Sprintf("hardcoded URL %q is not supported in the MVP", head.literal)
	case head.configKey == "":
		return "", "", "base URL is not read from configuration"
	}
	var path strings.Builder
	for _, p := range parts[1:] {
		if p.literal != "" {
			path.WriteString(p.literal)
		} else {
			path.WriteString("{}")
		}
	}
	return head.configKey, normalizePath(path.String()), ""
}

func (a *analysis) urlParts(fd *ast.FuncDecl, expr ast.Expr, depth int) []urlPart {
	if depth > 8 {
		return []urlPart{{dynamic: true}}
	}
	if s, ok := a.constString(expr); ok {
		return []urlPart{{literal: s}}
	}
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return a.urlParts(fd, e.X, depth+1)
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return append(a.urlParts(fd, e.X, depth+1), a.urlParts(fd, e.Y, depth+1)...)
		}
	case *ast.CallExpr:
		if fn := a.funcOf(e.Fun); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "os" && fn.Name() == "Getenv" && len(e.Args) == 1 {
			if key, ok := a.constString(e.Args[0]); ok {
				return []urlPart{{configKey: key}}
			}
		}
	case *ast.Ident:
		v, ok := a.info.Uses[e].(*types.Var)
		if !ok {
			break
		}
		if isParam(a.info, fd, v) {
			return []urlPart{{parameter: v.Name()}}
		}
		if rhs := singleAssignment(a.info, fd, v); rhs != nil {
			return a.urlParts(fd, rhs, depth+1)
		}
	}
	return []urlPart{{dynamic: true}}
}

func isParam(info *types.Info, fd *ast.FuncDecl, v *types.Var) bool {
	for _, field := range fd.Type.Params.List {
		for _, name := range field.Names {
			if info.Defs[name] == v {
				return true
			}
		}
	}
	return false
}

func singleAssignment(info *types.Info, fd *ast.FuncDecl, v *types.Var) ast.Expr {
	var rhs ast.Expr
	count := 0
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, l := range as.Lhs {
			id, ok := l.(*ast.Ident)
			if ok && (info.Defs[id] == v || info.Uses[id] == v) {
				count++
				rhs = as.Rhs[i]
			}
		}
		return true
	})
	if count != 1 {
		return nil
	}
	return rhs
}

func (a *analysis) funcOf(expr ast.Expr) *types.Func {
	switch e := expr.(type) {
	case *ast.Ident:
		fn, _ := a.info.Uses[e].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if sel, ok := a.info.Selections[e]; ok {
			fn, _ := sel.Obj().(*types.Func)
			return fn
		}
		fn, _ := a.info.Uses[e.Sel].(*types.Func)
		return fn
	}
	return nil
}

func (a *analysis) constString(expr ast.Expr) (string, bool) {
	tv, ok := a.info.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

func (a *analysis) pos(n ast.Node) string {
	p := a.fset.Position(n.Pos())
	return fmt.Sprintf("%s:%d", filepath.Base(p.Filename), p.Line)
}

func (a *analysis) schema(t types.Type) *contract.Schema {
	return a.schemaOf(t, map[types.Type]bool{})
}

func (a *analysis) schemaOf(t types.Type, seen map[types.Type]bool) *contract.Schema {
	if t == nil {
		return &contract.Schema{Type: "unknown", Nullable: contract.NullableUnknown}
	}
	if p, ok := t.(*types.Pointer); ok {
		s := a.schemaOf(p.Elem(), seen)
		s.Nullable = contract.NullableYes
		return s
	}
	if named, ok := t.(*types.Named); ok {
		obj := named.Obj()
		if obj.Pkg() != nil && obj.Pkg().Path() == "time" && obj.Name() == "Time" {
			return &contract.Schema{Type: "string", Nullable: contract.NullableNo}
		}
		if values := a.enumValues(named); len(values) > 0 {
			return &contract.Schema{Type: "string", Nullable: contract.NullableNo, Enum: values}
		}
		if seen[named] {
			return &contract.Schema{Type: "object", Nullable: contract.NullableNo}
		}
		seen[named] = true
		defer delete(seen, named)
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return &contract.Schema{Type: basicType(u), Nullable: contract.NullableNo}
	case *types.Slice:
		return &contract.Schema{Type: "array", Nullable: contract.NullableYes, Items: a.schemaOf(u.Elem(), seen)}
	case *types.Array:
		return &contract.Schema{Type: "array", Nullable: contract.NullableNo, Items: a.schemaOf(u.Elem(), seen)}
	case *types.Map:
		return &contract.Schema{Type: "object", Nullable: contract.NullableYes}
	case *types.Struct:
		s := &contract.Schema{Type: "object", Nullable: contract.NullableNo, Properties: map[string]*contract.Schema{}}
		a.addFields(s, u, seen)
		return s
	}
	return &contract.Schema{Type: "unknown", Nullable: contract.NullableUnknown}
}

func (a *analysis) addFields(s *contract.Schema, st *types.Struct, seen map[types.Type]bool) {
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		name, opts, _ := strings.Cut(reflect.StructTag(st.Tag(i)).Get("json"), ",")
		if name == "-" {
			continue
		}
		if f.Embedded() && name == "" {
			if inner, ok := deref(f.Type()).Underlying().(*types.Struct); ok {
				a.addFields(s, inner, seen)
				continue
			}
		}
		if !f.Exported() {
			continue
		}
		if name == "" {
			name = f.Name()
		}
		field := a.schemaOf(f.Type(), seen)
		if strings.Contains(","+opts+",", ",omitempty,") {
			field.Nullable = contract.NullableYes
		}
		s.Properties[name] = field
	}
}

func (a *analysis) enumValues(named *types.Named) []string {
	if b, ok := named.Underlying().(*types.Basic); !ok || b.Info()&types.IsString == 0 {
		return nil
	}
	scope := named.Obj().Pkg().Scope()
	var values []string
	for _, name := range scope.Names() {
		c, ok := scope.Lookup(name).(*types.Const)
		if ok && types.Identical(c.Type(), named) {
			values = append(values, constant.StringVal(c.Val()))
		}
	}
	sort.Strings(values)
	return values
}

func basicType(b *types.Basic) string {
	switch {
	case b.Info()&types.IsString != 0:
		return "string"
	case b.Info()&types.IsInteger != 0:
		return "integer"
	case b.Info()&types.IsFloat != 0:
		return "number"
	case b.Info()&types.IsBoolean != 0:
		return "boolean"
	}
	return "unknown"
}

func deref(t types.Type) types.Type {
	if p, ok := t.(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

func normalizePath(p string) string {
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		if p[i] == '{' {
			if j := strings.IndexByte(p[i:], '}'); j >= 0 {
				b.WriteString("{}")
				i += j
				continue
			}
		}
		b.WriteByte(p[i])
	}
	return b.String()
}
