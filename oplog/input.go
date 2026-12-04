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
// ParseInput can still consume it, and stores a copy for the operation log.
func stashInput(r *web.Request) *web.Request {
	input := captureInput(r)
	if len(input) == 0 {
		return r
	}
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
	if err != nil {
		return nil
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if len(bytes.TrimSpace(raw)) == 0 {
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
	for name, meta := range files {
		data[name] = meta
	}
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
	return fitToBudget(out, maxLoggedInputBytes)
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
			for _, rest := range fields[i:] {
				out[rest.key] = truncatedMarker(rest.size)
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
		for _, rest := range fields[i+1:] {
			out[rest.key] = truncatedMarker(rest.size)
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
		raw, err := json.Marshal(v)
		if err != nil || len(raw) <= budget {
			return v
		}
		return clipField(string(raw), budget)
	default:
		raw, err := json.Marshal(v)
		if err != nil || len(raw) <= budget {
			return v
		}
		return clipField(string(raw), budget)
	}
}

func clipField(value string, budget int) string {
	if budget <= 0 {
		return "…[truncated]"
	}
	if len(value) <= budget {
		return value
	}
	// Leave room for the marker when possible.
	marker := "…[truncated]"
	keep := budget - len(marker)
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
