package reports

import (
	"fmt"
	"strings"
)

// FormatUSD writes micros of a US dollar as dollars: at least two decimals, at
// most six, with trailing zeros beyond two removed. 12_500_000 is "$12.50" and
// 1_234 is "$0.001234". Negative amounts keep the sign in front of the dollar sign.
func FormatUSD(micros int64) string {
	sign := ""
	u := uint64(micros)
	if micros < 0 {
		sign = "-"
		u = -u
	}
	whole, frac := u/1_000_000, u%1_000_000
	f := strings.TrimRight(fmt.Sprintf("%06d", frac), "0")
	for len(f) < 2 {
		f += "0"
	}
	return fmt.Sprintf("%s$%d.%s", sign, whole, f)
}
