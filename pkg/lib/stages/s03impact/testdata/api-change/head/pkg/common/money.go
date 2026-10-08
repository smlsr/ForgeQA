package common

// Total returns the price with tax.
func Total(cents int64) int64 {
	return cents + cents*10/100
}
