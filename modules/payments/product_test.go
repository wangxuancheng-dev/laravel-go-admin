package payments_test

import (
	"testing"

	"app/modules/payments"
	"app/tests"
)

func TestAssertMajorInRange(t *testing.T) {
	ctx := tests.New(t).Context()
	for _, tc := range []struct {
		name            string
		min, max, major int64
		scale           int64
		wantErr         string
	}{
		{"unbounded", 0, 0, 1000000, 1, ""},
		{"below minimum", 5, 0, 4, 1, "Amount must be at least 5."},
		{"minimum only", 5, 0, 100, 1, ""},
		{"maximum only", 0, 10, 1, 1, ""},
		{"above maximum", 0, 10, 11, 1, "Amount must be at most 10."},
		{"inclusive minimum", 5, 10, 5, 1, ""},
		{"inclusive maximum", 5, 10, 10, 1, ""},
		{"fixed amount", 5, 5, 5, 1, ""},
		{"outside range", 5, 10, 11, 1, "Amount must be between 5 and 10."},
		// Unbounded still stops where minor units would overflow int64.
		{"largest scaled amount", 0, 0, 92233720368547758, 100, ""},
		{"scaled amount overflows", 0, 0, 92233720368547759, 100, "Amount must be at most 92233720368547758."},
		{"overflow with a minimum", 5, 0, 92233720368547759, 100, "Amount must be between 5 and 92233720368547758."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			product := payments.Product{MinAmount: tc.min, MaxAmount: tc.max, AmountScale: tc.scale}
			err := payments.AssertMajorInRange(ctx, product, tc.major)
			if (err == nil) != (tc.wantErr == "") || (err != nil && err.Error() != tc.wantErr) {
				t.Fatalf("AssertMajorInRange(%d) = %v, want %q", tc.major, err, tc.wantErr)
			}
		})
	}
}
