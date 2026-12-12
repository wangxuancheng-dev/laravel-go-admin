package csvsafe

import (
	"encoding/csv"
	"io"
)

// Write writes header and then one line per row, each cell made safe by Row.
func Write[T any](w io.Writer, header []string, rows []T, cells func(T) []string) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		if err := cw.Write(Row(cells(row)...)); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
