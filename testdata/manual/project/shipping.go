package moonpost

// ShippingCents returns the shipping charge for a nonnegative subtotal in cents.
// Orders of at least 5,000 cents qualify for free shipping.
func ShippingCents(subtotalCents int) int {
	if subtotalCents >= 5000 {
		return 0
	}

	return 500
}
