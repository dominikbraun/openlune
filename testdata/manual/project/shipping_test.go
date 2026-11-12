package moonpost

import "testing"

func TestShippingCents(t *testing.T) {
	for _, test := range []struct {
		name          string
		subtotalCents int
		wantCents     int
	}{
		{
			name:          "empty order",
			subtotalCents: 0,
			wantCents:     500,
		},
		{
			name:          "below free shipping",
			subtotalCents: 4999,
			wantCents:     500,
		},
		{
			name:          "at free shipping",
			subtotalCents: 5000,
			wantCents:     0,
		},
		{
			name:          "above free shipping",
			subtotalCents: 5001,
			wantCents:     0,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if gotCents := ShippingCents(test.subtotalCents); gotCents != test.wantCents {
				t.Fatalf("ShippingCents(%d) = %d, want %d", test.subtotalCents, gotCents, test.wantCents)
			}
		})
	}
}
