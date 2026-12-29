package main

import (
	"go/ast"
	"go/token"
	"go/types"
)

// measurer computes the cognitive complexity of a function as SonarSource defines it, with the
// same results as gocognit, and collects the functions it refers to.
type measurer struct {
	info       *types.Info
	own        int
	nestable   int
	references []reference
}

func measureNode(info *types.Info, node ast.Node) *measurer {
	m := &measurer{info: info, references: []reference{}}
	m.walk(node, 0)
	return m
}

func (m *measurer) walk(root ast.Node, nesting int) {
	ast.Inspect(root, func(node ast.Node) bool {
		return m.visit(node, nesting)
	})
}

// visit measures the node and reports whether its children are still to be walked.
func (m *measurer) visit(node ast.Node, nesting int) bool {
	switch n := node.(type) {
	case *ast.IfStmt:
		m.structure(nesting)
		m.branches(n, nesting)
	case *ast.ForStmt:
		m.nest(nesting, n.Body, stmt(n.Init), expr(n.Cond), stmt(n.Post))
	case *ast.RangeStmt:
		m.nest(nesting, n.Body, n.X)
	case *ast.SwitchStmt:
		m.nest(nesting, n.Body, stmt(n.Init), expr(n.Tag))
	case *ast.TypeSwitchStmt:
		m.nest(nesting, n.Body, stmt(n.Init), n.Assign)
	case *ast.SelectStmt:
		m.nest(nesting, n.Body)
	case *ast.FuncLit:
		m.walk(n.Body, nesting+1)
	case *ast.BranchStmt:
		if n.Label != nil {
			m.own++
		}
	case *ast.BinaryExpr:
		if !isLogical(n) {
			return true
		}
		m.logical(n, nesting)
	case *ast.Ident:
		if used, ok := m.info.Uses[n].(*types.Func); ok && !isInterfaceMethod(used) {
			m.references = append(m.references, reference{To: used.Origin().FullName(), Nesting: nesting})
		}
	default:
		return true
	}
	return false
}

// structure counts one control structure, plus one for each level it is nested in.
func (m *measurer) structure(nesting int) {
	m.own += 1 + nesting
	m.nestable++
}

// nest counts a structure whose body is one level deeper than its header.
func (m *measurer) nest(nesting int, body *ast.BlockStmt, header ...ast.Node) {
	m.structure(nesting)
	for _, part := range header {
		if part != nil {
			m.walk(part, nesting)
		}
	}
	m.walk(body, nesting+1)
}

// branches walks an if statement; each else costs one, whatever its nesting.
func (m *measurer) branches(n *ast.IfStmt, nesting int) {
	if n.Init != nil {
		m.walk(n.Init, nesting)
	}
	m.walk(n.Cond, nesting)
	m.walk(n.Body, nesting+1)
	if n.Else == nil {
		return
	}
	m.own++
	if chained, ok := n.Else.(*ast.IfStmt); ok {
		m.branches(chained, nesting)
		return
	}
	m.walk(n.Else, nesting+1)
}

// logical counts one for each run of the same operator: `a && b && c` is 1, `a && b || c` is 2.
func (m *measurer) logical(root *ast.BinaryExpr, nesting int) {
	last := token.ILLEGAL
	var flatten func(operand ast.Expr)
	flatten = func(operand ast.Expr) {
		binary, ok := operand.(*ast.BinaryExpr)
		if !ok || !isLogical(binary) {
			m.walk(operand, nesting)
			return
		}
		flatten(binary.X)
		if binary.Op != last {
			m.own++
			last = binary.Op
		}
		flatten(binary.Y)
	}
	flatten(root)
}

func isLogical(n *ast.BinaryExpr) bool { return n.Op == token.LAND || n.Op == token.LOR }

// stmt and expr turn an absent part of a statement into a nil ast.Node.
func stmt(part ast.Stmt) ast.Node {
	if part == nil {
		return nil
	}
	return part
}

func expr(part ast.Expr) ast.Node {
	if part == nil {
		return nil
	}
	return part
}
