package main

import (
	"go/ast"
	"go/types"
)

// width counts the values a function exchanges with its caller: parameters and results, without
// the context and the error that every function carries. A struct private to the package does not
// hide what travels inside it: it counts as the fields the function uses, also as the receiver.
func width(info *types.Info, declared *ast.FuncDecl, object *types.Func) int {
	signature := object.Signature()
	fields := usedFields(info, declared.Body)
	total := 0
	for parameter := range signature.Params().Variables() {
		switch {
		case isPlumbing(parameter):
		case isPrivateStruct(parameter):
			total += max(1, fields[parameter])
		default:
			total++
		}
	}
	for result := range signature.Results().Variables() {
		if !isPlumbing(result) {
			total++
		}
	}
	if receiver := signature.Recv(); receiver != nil && isPrivateStruct(receiver) {
		total += fields[receiver]
	}
	return total
}

func isPlumbing(v *types.Var) bool {
	name := v.Type().String()
	return name == "context.Context" || name == "error"
}

func isPrivateStruct(v *types.Var) bool {
	named, ok := pointee(v.Type()).(*types.Named)
	if !ok || named.Obj().Exported() || named.Obj().Pkg() != v.Pkg() {
		return false
	}
	_, ok = named.Underlying().(*types.Struct)
	return ok
}

// usedFields counts the different fields the body reads or writes of each variable.
func usedFields(info *types.Info, body *ast.BlockStmt) map[types.Object]int {
	type access struct{ holder, field types.Object }
	seen := map[access]bool{}
	count := map[types.Object]int{}
	ast.Inspect(body, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		holder, ok := selector.X.(*ast.Ident)
		if !ok {
			return true
		}
		field, ok := info.Uses[selector.Sel].(*types.Var)
		used := access{info.Uses[holder], field}
		if ok && !seen[used] {
			seen[used] = true
			count[used.holder]++
		}
		return true
	})
	return count
}
