package main

import (
	"go/ast"
	"go/token"
)

func (walker *sinkWalker) joinFindings(sum *ast.BinaryExpr, kind shape) []finding {
	if sum.Op != token.ADD {
		return nil
	}
	position := walker.files.Position(sum.Pos())
	var found []finding
	partly := false
	for _, part := range walker.piecesOf(sum) {
		if part.dynamic {
			partly = partly || part.literal
			continue
		}
		if isProse(part.text) && !isExempt(position, part.text, kind) {
			found = append(found, finding{position: position, text: part.text})
		}
	}
	if partly && len(found) == 0 {
		found = append(found, finding{position: position, text: dynamicJoinText})
	}
	return found
}

func (walker *sinkWalker) piecesOf(expr ast.Expr) []piece {
	switch typed := expr.(type) {
	case *ast.BinaryExpr:
		if typed.Op != token.ADD {
			return []piece{{}}
		}
		return joinPieces(walker.piecesOf(typed.X), walker.piecesOf(typed.Y))
	case *ast.Ident:
		return walker.namePieces(typed.Name)
	}
	if text, ok := walker.textOf(expr); ok {
		return []piece{{text: text, literal: isProse(text)}}
	}
	return []piece{{}}
}

func (walker *sinkWalker) namePieces(name string) []piece {
	if walker.resolving[name] {
		return []piece{{}}
	}
	walker.resolving[name] = true
	defer delete(walker.resolving, name)
	values, isLocal := walker.localValues(name)
	if !isLocal {
		value, bound := walker.constants[name]
		if !bound || value == nil {
			return []piece{{}}
		}
		return walker.piecesOf(value)
	}
	var all []piece
	for _, value := range values {
		all = append(all, walker.assignedPieces(value)...)
	}
	return distinctPieces(all)
}

func (walker *sinkWalker) assignedPieces(value ast.Expr) []piece {
	switch value.(type) {
	case nil:
		return []piece{{dynamic: true}}
	case *ast.Ident, *ast.BinaryExpr:
		return walker.piecesOf(value)
	}
	if text, ok := walker.textOf(value); ok {
		return []piece{{text: text, literal: isProse(text)}}
	}
	return []piece{{dynamic: true}}
}

func joinPieces(left, right []piece) []piece {
	if len(left)*len(right) > maxPieces {
		return []piece{{}}
	}
	joined := make([]piece, 0, len(left)*len(right))
	for _, head := range left {
		for _, tail := range right {
			joined = append(joined, piece{text: head.text + tail.text, literal: head.literal || tail.literal, dynamic: head.dynamic || tail.dynamic})
		}
	}
	return distinctPieces(joined)
}

func distinctPieces(pieces []piece) []piece {
	seen := make(map[piece]bool, len(pieces))
	distinct := make([]piece, 0, len(pieces))
	for _, part := range pieces {
		if !seen[part] {
			seen[part] = true
			distinct = append(distinct, part)
		}
	}
	if len(distinct) > maxPieces {
		return []piece{{}}
	}
	return distinct
}

func (walker *sinkWalker) nameProseFindings(ident *ast.Ident, kind shape) []finding {
	values, isLocal := walker.localValues(ident.Name)
	if !isLocal {
		if sentinel, ok := walker.printedSentinel(ident); ok {
			return []finding{sentinel}
		}
		if sentence, ok := walker.proseOf(ident, kind); ok {
			return []finding{sentence}
		}
		return nil
	}
	if walker.resolving[ident.Name] {
		return nil
	}
	walker.resolving[ident.Name] = true
	defer delete(walker.resolving, ident.Name)
	var found []finding
	for _, value := range values {
		if value != nil {
			found = append(found, walker.proseFindings(value, kind)...)
		}
	}
	return found
}
