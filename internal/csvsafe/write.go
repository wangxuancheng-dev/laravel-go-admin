package csvsafe

import (
	"encoding/csv"
	"io"
)

// Writer writes CSV lines with every cell made safe by Row, for exports that
// stream their rows a batch at a time.
type Writer struct {
	cw *csv.Writer
}

// NewWriter starts a CSV on w with its header line.
func NewWriter(w io.Writer, header []string) (*Writer, error) {
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return nil, err
	}
	return &Writer{cw: cw}, nil
}

// Write writes one line.
func (w *Writer) Write(cells ...string) error {
	return w.cw.Write(Row(cells...))
}

// Flush writes any buffered lines and reports the first write error.
func (w *Writer) Flush() error {
	w.cw.Flush()
	return w.cw.Error()
}

// Write writes header and then one line per row.
func Write[T any](w io.Writer, header []string, rows []T, cells func(T) []string) error {
	cw, err := NewWriter(w, header)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := cw.Write(cells(row)...); err != nil {
			return err
		}
	}
	return cw.Flush()
}
