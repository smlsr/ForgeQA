package api

import (
	"encoding/json"
	"net/http"

	"example.com/orders/pkg/common"
)

// GetOrder writes one order.
func GetOrder(w http.ResponseWriter, r *http.Request) {
	cents := int64(1000)
	_ = json.NewEncoder(w).Encode(map[string]any{"id": "o1", "cents": cents, "totalCents": common.Total(cents)})
}
