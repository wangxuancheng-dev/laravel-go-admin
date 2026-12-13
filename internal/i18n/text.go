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

// IsZero reports whether t holds nothing.
func (t Text) IsZero() bool {
	return t.Key == "" && t.Literal == ""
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

// Scan reads Text stored by Value. Plain text, written before copy was
// stored as JSON, reads as a literal.
func (t *Text) Scan(src any) error {
	*t = Text{}
	raw, err := scanned(src)
	if err != nil || raw == "" {
		return err
	}
	if !strings.HasPrefix(raw, "{") {
		*t = Literal(raw)
		return nil
	}
	return json.Unmarshal([]byte(raw), t)
}

// Lines is a log kept to be read later, one Text per line, such as a
// scheduled task's output. It is stored as a JSON array.
type Lines []Text

// In renders l in loc, one line per entry.
func (l Lines) In(loc Locale) string {
	out := make([]string, len(l))
	for i, line := range l {
		out[i] = line.In(loc)
	}
	return strings.Join(out, "\n")
}

// Value stores Lines as JSON.
func (l Lines) Value() (driver.Value, error) {
	raw, err := json.Marshal(l)
	return string(raw), err
}

// Scan reads Lines stored by Value. Plain text, written before copy was
// stored as JSON, reads as one literal per line.
func (l *Lines) Scan(src any) error {
	*l = nil
	raw, err := scanned(src)
	if err != nil || raw == "" {
		return err
	}
	if raw != "null" && !strings.HasPrefix(raw, "[") {
		for line := range strings.SplitSeq(raw, "\n") {
			*l = append(*l, Literal(line))
		}
		return nil
	}
	return json.Unmarshal([]byte(raw), l)
}

func scanned(src any) (string, error) {
	switch v := src.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	default:
		return "", fmt.Errorf("i18n: cannot scan %T", src)
	}
}

// Error is an error whose message is catalog copy, so whoever shows it can
// do so in the reader's language.
type Error struct {
	Text Text
}

// NewError is an Error with the catalog text for key and its fills.
func NewError(key string, kv ...string) error {
	return &Error{Text: Key(key, kv...)}
}

func (e *Error) Error() string {
	return e.Text.String()
}

// TextOf is err's message as Text: the catalog copy when err is an Error,
// or the message as written otherwise (a wrapped Error keeps its wrapper's
// words, so they aren't lost).
func TextOf(err error) Text {
	if e, ok := err.(*Error); ok {
		return e.Text
	}
	return Literal(err.Error())
}
