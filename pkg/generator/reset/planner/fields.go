package planner

import (
	"fmt"
	"go/types"
	"strings"
)

func writeReset(source *strings.Builder, ctx *renderContext, expression string, typ types.Type, indent string) {
	if param, ok := typ.(*types.TypeParam); ok {
		zero := ctx.freshName("zero" + param.Obj().Name())
		fmt.Fprintf(source, "%svar %s %s\n", indent, zero, param.Obj().Name())
		fmt.Fprintf(source, "%s%s = %s\n", indent, expression, zero)
		return
	}

	switch underlying := typ.Underlying().(type) {
	case *types.Basic:
		writeBasicReset(source, expression, underlying, indent)
	case *types.Slice:
		fmt.Fprintf(source, "%s%s = (%s)[:0]\n", indent, expression, expression)
	case *types.Map:
		fmt.Fprintf(source, "%sclear(%s)\n", indent, expression)
	case *types.Array:
		fmt.Fprintf(source, "%s%s = %s{}\n", indent, expression, ctx.typeString(typ))
	case *types.Chan, *types.Signature:
		fmt.Fprintf(source, "%s%s = nil\n", indent, expression)
	case *types.Pointer:
		fmt.Fprintf(source, "%sif %s != nil {\n", indent, expression)
		writeReset(source, ctx, "*("+expression+")", underlying.Elem(), indent+"\t")
		fmt.Fprintf(source, "%s}\n", indent)
	case *types.Struct:
		if hasResetMethod(ctx, typ) {
			fmt.Fprintf(source, "%s(%s).Reset()\n", indent, expression)
		} else {
			fmt.Fprintf(source, "%s%s = %s{}\n", indent, expression, ctx.typeString(typ))
		}
	case *types.Interface:
		fmt.Fprintf(source, "%sif resetter, ok := (%s).(interface{ Reset() }); ok && %s != nil {\n", indent, expression, expression)
		fmt.Fprintf(source, "%s\tresetter.Reset()\n", indent)
		fmt.Fprintf(source, "%s} else {\n", indent)
		fmt.Fprintf(source, "%s\t%s = nil\n", indent, expression)
		fmt.Fprintf(source, "%s}\n", indent)
	}
}

func namedTypeKey(named *types.Named) string {
	obj := named.Obj()
	if obj.Pkg() == nil {
		return obj.Name()
	}

	return obj.Pkg().Path() + "." + obj.Name()
}

func hasResetMethod(ctx *renderContext, typ types.Type) bool {
	if named, ok := types.Unalias(typ).(*types.Named); ok {
		if _, exists := ctx.resettable[namedTypeKey(named)]; exists {
			return true
		}
	}

	candidates := []types.Type{typ}
	if _, ok := typ.Underlying().(*types.Pointer); !ok {
		candidates = append(candidates, types.NewPointer(typ))
	}

	for _, candidate := range candidates {
		methods := types.NewMethodSet(candidate)
		for selection := range methods.Methods() {
			method, ok := selection.Obj().(*types.Func)
			if !ok || method.Name() != "Reset" {
				continue
			}

			signature := method.Type().(*types.Signature)
			if signature.Params().Len() == 0 && signature.Results().Len() == 0 {
				return true
			}
		}
	}

	return false
}

func writeBasicReset(source *strings.Builder, expression string, typ *types.Basic, indent string) {
	var zero string
	switch typ.Kind() {
	case types.Bool:
		zero = "false"
	case types.String:
		zero = `""`
	case types.Int, types.Int8, types.Int16, types.Int32, types.Int64,
		types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64, types.Uintptr,
		types.Float32, types.Float64, types.Complex64, types.Complex128:
		zero = "0"
	case types.UnsafePointer:
		zero = "nil"
	default:
		return
	}

	fmt.Fprintf(source, "%s%s = %s\n", indent, expression, zero)
}
