package i18n

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
)

// Text is server copy kept to be read later, such as a notification. It holds
// a catalog key and its fills rather than one language's sentence, so each
// reader sees it in their own language. Literal is text a person wrote (an
// announcement's title), shown as written in every language.
type Text struct {
	Key     string          `json:"key,omitempty"`
	Fill    map[string]Text `json:"fill,omitempty"`
	Literal string          `json:"text,omitempty"`
}

// Key is the catalog text for key, with each kv pair filling a {placeholder}
// with a value shown as given.
func Key(key string, kv ...string) Text {
	t := Text{Key: key}
	for i := 0; i+1 < len(kv); i += 2 {
		t = t.With(kv[i], Literal(kv[i+1]))
	}
	return t
}

// Literal is text shown as written, whatever the reader's language.
func Literal(text string) Text {
	return Text{Literal: text}
}

// With fills placeholder name with fill, for a value that is itself catalog
// copy (the kind of operation that failed).
func (t Text) With(name string, fill Text) Text {
	fills := make(map[string]Text, len(t.Fill)+1)
	maps.Copy(fills, t.Fill)
	fills[name] = fill
	t.Fill = fills
	return t
}

// In renders t in loc, falling back to English where loc has no translation.
func (t Text) In(loc Locale) string {
	if t.Key == "" {
		return t.Literal
	}
	text := lookup(loc, t.Key)
	if len(t.Fill) == 0 {
		return text
	}
	// One pass, so a filled value that contains "{name}" stays as written.
	pairs := make([]string, 0, len(t.Fill)*2)
	for name, fill := range t.Fill {
		pairs = append(pairs, "{"+name+"}", fill.In(loc))
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

// String is t in English.
func (t Text) String() string {
	return t.In(English)
}

// Value stores Text as JSON.
func (t Text) Value() (driver.Value, error) {
	raw, err := json.Marshal(t)
	return string(raw), err
}

// Scan reads Text stored by Value.
func (t *Text) Scan(src any) error {
	var raw []byte
	switch v := src.(type) {
	case nil:
		*t = Text{}
		return nil
	case string:
		raw = []byte(v)
	case []byte:
		raw = v
	default:
		return fmt.Errorf("i18n: cannot scan %T into Text", src)
	}
	*t = Text{}
	return json.Unmarshal(raw, t)
}
