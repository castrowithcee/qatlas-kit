package codemetrics

import (
	"go/ast"
	"go/parser"
	"go/token"
)

// goFuncs measures the functions of one Go file with the parser of the standard library. A closure counts to
// the function around it. The parser bounds the nesting depth, which also bounds the walks over its tree.
func goFuncs(_ *syntax, path string, src []byte) ([]Func, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
	// The tree of a file with errors still holds the comments in front of the package clause.
	if f != nil && ast.IsGenerated(f) {
		return nil, ErrGenerated
	}
	if err != nil {
		return nil, err
	}
	// A "//line" directive must not move a function out of the file.
	line := func(p token.Pos) int { return fset.PositionFor(p, false).Line }
	var funcs []Func
	for _, decl := range f.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok {
			funcs = append(funcs, Func{Path: path, Name: qualify("", goFuncName(fd)), Start: line(fd.Pos()),
				End: line(fd.End()), Complexity: goComplexity(fd)})
		}
	}
	return funcs, nil
}

func goFuncName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name + "." + fd.Name.Name
		default:
			return "?." + fd.Name.Name
		}
	}
}

// goComplexity counts like gocyclo: 1 plus branches, non-default cases and short-circuit operators.
func goComplexity(fd *ast.FuncDecl) int {
	c := 1
	ast.Inspect(fd, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			c++
		case *ast.CaseClause:
			if x.List != nil {
				c++
			}
		case *ast.CommClause:
			if x.Comm != nil {
				c++
			}
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				c++
			}
		}
		return true
	})
	return c
}
