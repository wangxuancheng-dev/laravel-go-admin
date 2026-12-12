package clocktz

import (
	"strings"

	"go.laravel.com/model"
)

// WhereRange narrows query to rows whose column falls within the local
// from/to values, read as DateRange reads them.
func WhereRange[T any](query *model.Builder[T], column string, zone Zone, fromRaw, toRaw string) (*model.Builder[T], error) {
	from, to, bounded, err := DateRange(zone, fromRaw, toRaw)
	if err != nil || !bounded {
		return query, err
	}
	if !from.IsZero() {
		query = query.Where(column, ">=", from)
	}
	if !to.IsZero() {
		query = query.Where(column, "<", to)
	}
	return query, nil
}

// RangeLabel names a from/to filter for a download's file name, or returns ""
// when neither side is set.
func RangeLabel(from, to string) string {
	from, to = fileStamp(from), fileStamp(to)
	switch {
	case from == "" && to == "":
		return ""
	case from == to:
		return from
	case to == "":
		return "from_" + from
	case from == "":
		return "to_" + to
	default:
		return from + "_to_" + to
	}
}

func fileStamp(raw string) string {
	return strings.NewReplacer(":", "-", "T", "_", " ", "_").Replace(strings.TrimSpace(raw))
}
