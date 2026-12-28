package oplog

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/web"
)

type inputCtxKey struct{}

var skipInputKeys = map[string]struct{}{
	"_token":  {},
	"_method": {},
	"_form":   {},
}

// maxLoggedInputBytes is the total size budget for logged request input.
// Fields are kept shortest-first so small params stay intact and only the
// longest trailing values are truncated. File parts never store content.
const maxLoggedInputBytes = 32 << 10 // 32 KiB

// stashInput reads and rewinds the body before the handler so multipart
// ParseInput can still consume it, and stores a redacted, size-capped copy.
func stashInput(r *web.Request) *web.Request {
	limits := r.Limits()
	if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mediaType == "multipart/form-data" {
		// Reading the body directly is held to Limits.Body, below what an upload may be.
		upload := limits
		upload.Body = limits.Uploads
		r.SetLimits(upload)
	}
	input := captureInput(r)
	r.SetLimits(limits)
	if len(input) == 0 {
		return r
	}
	// Redact before truncating so nested secrets are not frozen inside a
	// clipped JSON string that RedactMap can no longer walk.
	input = RedactMap(input, redactKeys(r))
	input = fitToBudget(input, maxLoggedInputBytes)
	return r.WithContext(context.WithValue(r.Context(), inputCtxKey{}, input))
}

func stashedInput(r *web.Request) map[string]any {
	input, _ := r.Context().Value(inputCtxKey{}).(map[string]any)
	return input
}

func captureInput(r *web.Request) map[string]any {
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType == "" {
		return nil
	}
	raw, err := io.ReadAll(r.Body)
	// Always restore what we read so a partial ReadAll failure does not leave
	// the handler with a half-consumed body.
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}

	var data map[string]any
	switch {
	case strings.Contains(mediaType, "json"):
		if err := json.Unmarshal(raw, &data); err != nil || data == nil {
			return nil
		}
	case mediaType == "application/x-www-form-urlencoded":
		values, err := url.ParseQuery(string(raw))
		if err != nil {
			return nil
		}
		data = nestForm(values)
	case mediaType == "multipart/form-data":
		data = multipartMap(raw, params["boundary"])
	default:
		return nil
	}
	return scrubSkipped(data)
}

func nestForm(values url.Values) map[string]any {
	data := map[string]any{}
	for _, key := range slices.Sorted(maps.Keys(values)) {
		path := formSegments(key)
		if len(path) == 0 {
			continue
		}
		for _, value := range values[key] {
			data = formAssign(data, path, value).(map[string]any)
		}
	}
	for key, value := range data {
		data[key] = formIndexed(value)
	}
	return data
}

const maxFormNesting = 64

func formSegments(name string) []string {
	if name == "" {
		return nil
	}
	open := strings.IndexByte(name, '[')
	if open <= 0 || !strings.HasSuffix(name, "]") {
		return []string{name}
	}
	path := []string{name[:open]}
	for _, part := range strings.Split(name[open+1:len(name)-1], "][") {
		if len(path) > maxFormNesting {
			return nil
		}
		path = append(path, part)
	}
	return path
}

func formAssign(current any, path []string, value any) any {
	if len(path) == 0 {
		return value
	}
	if path[0] == "" {
		list, _ := current.([]any)
		return append(list, formAssign(nil, path[1:], value))
	}
	node, ok := current.(map[string]any)
	if !ok {
		node = map[string]any{}
	}
	node[path[0]] = formAssign(node[path[0]], path[1:], value)
	return node
}

func formIndexed(value any) any {
	switch value := value.(type) {
	case []any:
		for i, item := range value {
			value[i] = formIndexed(item)
		}
		return value
	case map[string]any:
		for key, item := range value {
			value[key] = formIndexed(item)
		}
		list := make([]any, len(value))
		for i := range list {
			item, ok := value[strconv.Itoa(i)]
			if !ok {
				return value
			}
			list[i] = item
		}
		return list
	default:
		return value
	}
}

func multipartMap(raw []byte, boundary string) map[string]any {
	if boundary == "" {
		return nil
	}
	reader := multipart.NewReader(bytes.NewReader(raw), boundary)
	values := url.Values{}
	files := map[string]any{}
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		name := part.FormName()
		if name == "" {
			_ = part.Close()
			continue
		}
		if part.FileName() != "" {
			// Never keep file bytes in the operation log — name only.
			files[name] = map[string]any{"filename": part.FileName(), "_file": true}
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			continue
		}
		value, err := io.ReadAll(io.LimitReader(part, maxLoggedInputBytes+1))
		_ = part.Close()
		if err != nil {
			continue
		}
		values.Add(name, string(value))
	}
	data := nestForm(values)
	maps.Copy(data, files)
	if len(data) == 0 {
		return nil
	}
	return data
}

func scrubSkipped(data map[string]any) map[string]any {
	if data == nil {
		return nil
	}
	out := make(map[string]any, len(data))
	for key, value := range data {
		if _, skip := skipInputKeys[key]; skip {
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

type sizedField struct {
	key   string
	value any
	size  int
}

// fitToBudget keeps shorter fields complete and only truncates the longest
// ones once the remaining budget is exceeded.
func fitToBudget(data map[string]any, budget int) map[string]any {
	if budget <= 0 || len(data) == 0 {
		return data
	}
	fields := make([]sizedField, 0, len(data))
	for key, value := range data {
		fields = append(fields, sizedField{key: key, value: value, size: valueSize(value)})
	}
	slices.SortFunc(fields, func(a, b sizedField) int {
		if a.size != b.size {
			return a.size - b.size
		}
		return strings.Compare(a.key, b.key)
	})

	out := make(map[string]any, len(fields))
	used := 0
	for i, field := range fields {
		remaining := budget - used
		if remaining <= 0 {
			if omitted := len(fields) - i; omitted > 0 {
				out["_omitted"] = omitted
			}
			break
		}
		if field.size <= remaining {
			out[field.key] = field.value
			used += field.size
			continue
		}
		out[field.key] = truncateValue(field.value, remaining)
		used = budget
		if omitted := len(fields) - i - 1; omitted > 0 {
			out["_omitted"] = omitted
		}
		break
	}
	return out
}

func valueSize(value any) int {
	raw, err := json.Marshal(value)
	if err != nil {
		return 0
	}
	return len(raw)
}

func truncateValue(value any, budget int) any {
	if budget <= 0 {
		return truncatedMarker(valueSize(value))
	}
	switch v := value.(type) {
	case string:
		return clipField(v, budget)
	case map[string]any:
		return fitToBudget(v, budget)
	case []any:
		return truncateSlice(v, budget)
	default:
		raw, err := json.Marshal(v)
		if err != nil || len(raw) <= budget {
			return v
		}
		return truncatedMarker(len(raw))
	}
}

func truncateSlice(values []any, budget int) any {
	if valueSize(values) <= budget {
		return values
	}
	out := make([]any, 0, len(values))
	used := 2 // []
	for i, item := range values {
		size := valueSize(item)
		extra := size
		if i > 0 {
			extra++ // comma
		}
		if used+extra > budget {
			out = append(out, truncatedMarker(valueSize(values[i:])))
			break
		}
		out = append(out, item)
		used += extra
	}
	return out
}

func clipField(value string, budget int) string {
	if budget <= 0 {
		return "…[truncated]"
	}
	if len(value) <= budget {
		return value
	}
	marker := "…[truncated]"
	keep := budget - len(marker)
	if keep < 1 {
		return marker
	}
	for keep > 0 && !utf8.ValidString(value[:keep]) {
		keep--
	}
	if keep < 1 {
		return marker
	}
	return value[:keep] + marker
}

func truncatedMarker(originalSize int) string {
	if originalSize <= 0 {
		return "…[truncated]"
	}
	return "…[truncated " + strconv.Itoa(originalSize) + "B]"
}
