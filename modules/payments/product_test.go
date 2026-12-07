package payments

import "testing"

func TestAssertMajorInRange(t *testing.T) {
	for _, tc := range []struct {
		name            string
		min, max, major int64
		wantErr         string
	}{
		{"unbounded", 0, 0, 1000000, ""},
		{"below minimum", 5, 0, 4, "Amount must be at least 5."},
		{"minimum only", 5, 0, 100, ""},
		{"maximum only", 0, 10, 1, ""},
		{"above maximum", 0, 10, 11, "Amount must be at most 10."},
		{"inclusive minimum", 5, 10, 5, ""},
		{"inclusive maximum", 5, 10, 10, ""},
		{"fixed amount", 5, 5, 5, ""},
		{"outside range", 5, 10, 11, "Amount must be between 5 and 10."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			product := Product{MinAmount: tc.min, MaxAmount: tc.max}
			err := AssertMajorInRange(product, tc.major)
			if (err == nil) != (tc.wantErr == "") || (err != nil && err.Error() != tc.wantErr) {
				t.Fatalf("AssertMajorInRange(%d) = %v, want %q", tc.major, err, tc.wantErr)
			}
		})
	}
}
