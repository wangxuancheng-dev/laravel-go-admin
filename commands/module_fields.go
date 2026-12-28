package commands

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// moduleField is one column of a scaffolded module, read from --fields.
type moduleField struct {
	Name    string // snake_case: the column, JSON and form name
	Kind    string
	Options []moduleOption // of an enum; the first is the default
	Zh      string
}

type moduleOption struct{ Value, Zh string }

const defaultModuleFields = "title:string:标题"

var (
	fieldKinds   = []string{"string", "text", "int", "decimal", "bool", "date", "enum"}
	fieldPattern = regexp.MustCompile(`^([a-z][a-z0-9]*(?:_[a-z0-9]+)*):([a-z]+)(?:\((.*)\))?(?::([^'"\\<>{}]+))?$`)
	optionValue  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	// Names the scaffold's own columns, query keys and methods already take.
	reservedFields = []string{"id", "created_at", "updated_at", "q", "page", "query", "rules", "table_name"}
)

// parseFields reads "title:string:标题,status:enum(open=进行中|done=完成):状态":
// name:type, an enum's options, and an optional Chinese label.
func parseFields(spec string) ([]moduleField, error) {
	var fields []moduleField
	for part := range strings.SplitSeq(spec, ",") {
		part = strings.TrimSpace(part)
		m := fieldPattern.FindStringSubmatch(part)
		if m == nil {
			return nil, fmt.Errorf("field %q: write name:type or name:type:中文, with a snake_case name", part)
		}
		field := moduleField{Name: m[1], Kind: m[2], Zh: strings.TrimSpace(m[4])}
		if !slices.Contains(fieldKinds, field.Kind) {
			return nil, fmt.Errorf("field %q: type must be one of %s", field.Name, strings.Join(fieldKinds, ", "))
		}
		if slices.Contains(reservedFields, field.Name) {
			return nil, fmt.Errorf("field %q: the scaffold uses this name itself", field.Name)
		}
		if slices.ContainsFunc(fields, func(f moduleField) bool { return f.GoName() == field.GoName() }) {
			return nil, fmt.Errorf("field %q is listed twice", field.Name)
		}
		if (field.Kind == "enum") != (m[3] != "") {
			return nil, fmt.Errorf("field %q: an enum, and only an enum, lists its options, as status:enum(open|done)", field.Name)
		}
		if field.Kind == "enum" {
			for option := range strings.SplitSeq(m[3], "|") {
				value, zh, _ := strings.Cut(strings.TrimSpace(option), "=")
				if !optionValue.MatchString(value) {
					return nil, fmt.Errorf("field %q: option %q must be a lowercase word", field.Name, value)
				}
				field.Options = append(field.Options, moduleOption{Value: value, Zh: zh})
			}
		}
		fields = append(fields, field)
	}
	if fields[0].Kind != "string" {
		return nil, fmt.Errorf("the first field names the record in lists and searches, so it must be a string")
	}
	return fields, nil
}

func (f moduleField) GoName() string {
	var out strings.Builder
	for word := range strings.SplitSeq(f.Name, "_") {
		switch word {
		case "id", "url", "ip", "api":
			out.WriteString(strings.ToUpper(word))
		default:
			out.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
	}
	return out.String()
}

func (f moduleField) GoType() string {
	switch f.Kind {
	case "int":
		return "int64"
	case "decimal":
		return "numeric.Decimal"
	case "bool":
		return "bool"
	}
	return "string"
}

// Label is the English label, which is also the translation key.
func (f moduleField) Label() string {
	words := strings.ReplaceAll(f.Name, "_", " ")
	return strings.ToUpper(words[:1]) + words[1:]
}

func (f moduleField) OptionsVar() string {
	name := f.GoName()
	return strings.ToLower(name[:1]) + name[1:] + "Options"
}

// Column is the migration's column. Dates are YYYY-MM-DD text, the app's form
// for wall-clock values (docs/timezone.md).
func (f moduleField) Column() string {
	name := strconv.Quote(f.Name)
	switch f.Kind {
	case "text":
		return "Text(" + name + ")"
	case "int":
		return "BigInteger(" + name + ").Default(0)"
	case "decimal":
		return "Decimal(" + name + ", 18, 2).Default(0)"
	case "bool":
		return "Boolean(" + name + ").Default(false)"
	case "date":
		return "String(" + name + `).Length(10).Default("")`
	case "enum":
		return "String(" + name + ").Default(" + strconv.Quote(f.Options[0].Value) + ")"
	}
	return "String(" + name + `).Default("")`
}

func (f moduleField) Rules() string {
	switch f.Kind {
	case "string":
		return "rule.Max(200)"
	case "text":
		return "rule.Max(5000)"
	case "decimal":
		return "rule.DecimalBetween(0, 2), rule.Between(-999_999_999_999, 999_999_999_999)"
	case "date":
		return `rule.DateFormat("2006-01-02")`
	case "enum":
		return "rule.Required, rule.In(" + f.OptionsVar() + "...)"
	}
	return ""
}

func (f moduleField) CSV() string {
	value := "row." + f.GoName()
	switch f.Kind {
	case "int":
		return "strconv.FormatInt(" + value + ", 10)"
	case "decimal":
		return value + ".String()"
	case "bool":
		return "strconv.FormatBool(" + value + ")"
	}
	return value
}

func (f moduleField) TSType() string {
	switch f.Kind {
	case "int":
		return "number"
	case "decimal":
		return "string | number"
	case "bool":
		return "boolean"
	}
	return "string"
}

// OpenAPI is the field's schema in the API document. Option values are quoted
// because YAML reads some words, such as true, as other types.
func (f moduleField) OpenAPI() string {
	switch f.Kind {
	case "int":
		return "{ type: integer }"
	case "decimal":
		return "{ type: string, description: A decimal number }"
	case "bool":
		return "{ type: boolean }"
	case "date":
		return "{ type: string, description: YYYY-MM-DD or empty }"
	case "enum":
		var values []string
		for _, option := range f.Options {
			values = append(values, "'"+option.Value+"'")
		}
		return "{ type: string, enum: [" + strings.Join(values, ", ") + "] }"
	}
	return "{ type: string }"
}

func (f moduleField) TSInitial() string {
	switch f.Kind {
	case "int", "decimal":
		return "String(item?." + f.Name + " ?? 0)"
	case "bool":
		return "item?." + f.Name + " ?? false"
	case "enum":
		return "item?." + f.Name + " ?? '" + f.Options[0].Value + "'"
	}
	return "item?." + f.Name + " ?? ''"
}

// Sample is a valid value for the generated feature test.
func (f moduleField) Sample() string {
	switch f.Kind {
	case "int":
		return "3"
	case "decimal":
		return "12.50"
	case "bool":
		return "1"
	case "date":
		return "2026-01-31"
	case "enum":
		return f.Options[0].Value
	}
	return "Sample"
}

// SampleJSON is Sample as a Go value for a JSON body.
func (f moduleField) SampleJSON() string {
	switch f.Kind {
	case "int":
		return "3"
	case "bool":
		return "true"
	}
	return strconv.Quote(f.Sample())
}
