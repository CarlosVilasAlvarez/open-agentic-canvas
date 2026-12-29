package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"regexp"
)

const (
	nameShape    = "name"
	literalShape = "literal"
)

type sourceFile struct {
	Path      string     `json:"path"`
	Functions []function `json:"functions"`
}

type function struct {
	Name   string          `json:"name"`
	Tokens []functionToken `json:"tokens"`
}

// Name is kept apart from Shape so that a renamed copy is still a copy.
type functionToken struct {
	Shape string `json:"shape"`
	Name  string `json:"name,omitempty"`
	Line  int    `json:"line"`

	pos token.Pos
}

// Raw strings hold SQL or prompts, so they are compared word by word.
var words = regexp.MustCompile(`\w+|[^\s\w]`)

// Comments, separators, delegating functions and plain fields repeat without being copies.
func tokenize(path string, source []byte) (sourceFile, error) {
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, path, source, parser.SkipObjectResolution)
	if err != nil {
		return sourceFile{}, fmt.Errorf("parse: %w", err)
	}
	all := scan(fset.File(parsed.FileStart), source)
	file := sourceFile{Path: path, Functions: []function{}}
	for _, declaration := range parsed.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Body == nil || onlyDelegates(fn.Body) {
			continue
		}
		file.Functions = append(file.Functions, function{Name: fn.Name.Name, Tokens: tokensOf(fn, all)})
	}
	return file, nil
}

func scan(file *token.File, source []byte) []functionToken {
	var all []functionToken
	var tokens scanner.Scanner
	// The parser already accepted the source, so there are no errors to handle.
	tokens.Init(file, source, nil, 0)
	for {
		pos, kind, text := tokens.Scan()
		at := functionToken{Line: file.Line(pos), pos: pos}
		switch {
		case kind == token.EOF:
			return all
		case kind == token.SEMICOLON || kind == token.COMMA:
		case kind == token.IDENT:
			at.Shape, at.Name = nameShape, text
			all = append(all, at)
		case kind == token.STRING && text[0] == '`':
			for _, word := range words.FindAllString(text, -1) {
				at.Shape = word
				all = append(all, at)
			}
		case kind.IsLiteral():
			at.Shape = literalShape
			all = append(all, at)
		default:
			at.Shape = kind.String()
			all = append(all, at)
		}
	}
}

func tokensOf(fn *ast.FuncDecl, all []functionToken) []functionToken {
	fields := plainFields(fn)
	tokens := []functionToken{}
	for _, at := range all {
		if within(fn, at.pos) && !withinAny(fields, at.pos) {
			tokens = append(tokens, at)
		}
	}
	return tokens
}

func within(node ast.Node, pos token.Pos) bool {
	return node.Pos() <= pos && pos < node.End()
}

func withinAny(nodes []ast.Node, pos token.Pos) bool {
	for _, node := range nodes {
		if within(node, pos) {
			return true
		}
	}
	return false
}

func onlyDelegates(body *ast.BlockStmt) bool {
	if len(body.List) == 0 {
		return true
	}
	if len(body.List) > 1 {
		return false
	}
	switch body.List[0].(type) {
	case *ast.ReturnStmt, *ast.ExprStmt:
		return !containsFunction(body)
	default:
		return false
	}
}

func containsFunction(body ast.Node) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		if _, ok := node.(*ast.FuncLit); ok {
			found = true
		}
		return !found
	})
	return found
}

func plainFields(fn *ast.FuncDecl) []ast.Node {
	var fields []ast.Node
	ast.Inspect(fn, func(node ast.Node) bool {
		pair, ok := node.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		if _, named := pair.Key.(*ast.Ident); !named || !isPlain(pair.Value) {
			return true
		}
		fields = append(fields, pair)
		return false
	})
	return fields
}

func isPlain(expression ast.Expr) bool {
	switch e := expression.(type) {
	case *ast.Ident, *ast.BasicLit:
		return true
	case *ast.SelectorExpr:
		return isPlain(e.X)
	case *ast.StarExpr:
		return isPlain(e.X)
	case *ast.UnaryExpr:
		return isPlain(e.X)
	case *ast.CallExpr:
		return len(e.Args) == 0 && isPlain(e.Fun)
	default:
		return false
	}
}
