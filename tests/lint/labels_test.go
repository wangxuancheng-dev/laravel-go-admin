package lint_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// A validation message names its field by the field's label: .Label("…"), or
// else its JSON name in words (merchant_id reads "merchant id"). Without a
// translation that English word lands inside a translated sentence, so every
// validated field's label must be in lang/zh.json.
func TestFieldLabelsAreTranslated(t *testing.T) {
	root := moduleRoot(t)
	catalog := readCatalogs(t, filepath.Join(root, "lang"), "zh.json")["zh.json"]
	var missing []string
	for label, where := range fieldLabels(t, root) {
		if _, ok := catalog[label]; !ok {
			missing = append(missing, strconv.Quote(label)+" ("+where+")")
		}
	}
	slices.Sort(missing)
	if len(missing) > 0 {
		t.Fatalf("field labels not translated in lang/zh.json (%d):\n  %s", len(missing), strings.Join(missing, "\n  "))
	}
}

// fieldLabels maps each label a validated field shows to a place it comes
// from. Fields are found by rule.Field(&x.Field, …), and their JSON names in
// the structs of the same package; list items by rule.Each(…).Label(…).
func fieldLabels(t *testing.T, root string) map[string]string {
	t.Helper()
	packages := map[string][]scannedFile{}
	walkGo(t, root, false, func(rel string, src []byte) error {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, rel, src, 0)
		if err != nil {
			return err
		}
		dir := path.Dir(rel)
		packages[dir] = append(packages[dir], scannedFile{fset: fset, file: file, rel: rel})
		return nil
	})

	labels := map[string]string{}
	for _, files := range packages {
		names := jsonNames(files)
		for _, f := range files {
			ruleName, ok := f.importName("go.laravel.com/validation/rule")
			if !ok {
				continue
			}
			labeled := map[*ast.CallExpr]bool{}
			ast.Inspect(f.file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				where := f.rel + ":" + strconv.Itoa(f.fset.Position(call.Pos()).Line)
				// rule.Field(&x.F, …).Label("…") and rule.Each(…).Label("…") name the field or its items.
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Label" && len(call.Args) == 1 {
					if inner, ok := sel.X.(*ast.CallExpr); ok && (isRule(inner, ruleName, "Field") || isRule(inner, ruleName, "Each")) {
						if label, ok := stringLit(call.Args[0]); ok {
							labels[label] = where
						}
						labeled[inner] = true
					}
					return true
				}
				// An item without a label reads as its path, such as "tags.0".
				if isRule(call, ruleName, "Each") && !labeled[call] {
					t.Errorf("%s: rule.Each needs .Label(\"… #:position\")", where)
					return true
				}
				if !isRule(call, ruleName, "Field") || labeled[call] || len(call.Args) == 0 {
					return true
				}
				ref, ok := call.Args[0].(*ast.UnaryExpr)
				if !ok {
					return true
				}
				field, ok := ref.X.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				for _, name := range names[field.Sel.Name] {
					labels[defaultLabel(name)] = where
				}
				return true
			})
		}
	}
	return labels
}

func isRule(call *ast.CallExpr, ruleName, name string) bool {
	pkg, fn := selector(call)
	return pkg == ruleName && fn == name
}

// jsonNames maps each struct field name in files to the JSON names it has.
func jsonNames(files []scannedFile) map[string][]string {
	names := map[string][]string{}
	for _, f := range files {
		ast.Inspect(f.file, func(n ast.Node) bool {
			st, ok := n.(*ast.StructType)
			if !ok {
				return true
			}
			for _, field := range st.Fields.List {
				if field.Tag == nil {
					continue
				}
				tag, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					continue
				}
				name, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
				if name == "" || name == "-" {
					continue
				}
				for _, ident := range field.Names {
					if !slices.Contains(names[ident.Name], name) {
						names[ident.Name] = append(names[ident.Name], name)
					}
				}
			}
			return true
		})
	}
	return names
}

// defaultLabel is the framework's label for a JSON name: its words in lower
// case, so last_name and lastName read "last name".
func defaultLabel(name string) string {
	var b strings.Builder
	for i, r := range name {
		if i > 0 && unicode.IsUpper(r) {
			b.WriteByte(' ')
		}
		if r == '_' {
			r = ' '
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}
