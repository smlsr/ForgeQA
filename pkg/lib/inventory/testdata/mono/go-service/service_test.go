package main

import (
	"context"
	"testing"

	"example.com/go-service/orders"
)

// @ac AC-1
func TestService_OrderIsStored(t *testing.T) {
	svc := orders.NewService(context.Background())
	svc.Handle("o-1")
}

// Total includes tax.
// @ac AC-2, AC-3
// @area orders
func TestService_TotalIncludesTax(t *testing.T) {
	orders.Total(1000)
}

func TestHTTP_AC4_Healthz(t *testing.T) {
	t.Run("sub", func(t *testing.T) {})
}

func BenchmarkTotal(b *testing.B) {
	orders.Total(1)
}
