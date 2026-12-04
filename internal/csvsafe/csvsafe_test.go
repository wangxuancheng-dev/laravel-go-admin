package csvsafe_test

import (
	"slices"
	"testing"

	"app/internal/csvsafe"
)

func TestRowQuotesFormulaCells(t *testing.T) {
	got := csvsafe.Row(`=HYPERLINK("http://evil")`, "+1", "-2", "@SUM(A1)", "\tx", "plain", "", "a=b")
	want := []string{`'=HYPERLINK("http://evil")`, "'+1", "'-2", "'@SUM(A1)", "'\tx", "plain", "", "a=b"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
