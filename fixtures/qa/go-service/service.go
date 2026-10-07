package main

import (
	"context"
	"errors"
	"os"
	"strconv"
)

// taxPercent is the sales tax added to every order total.
const taxPercent = 8

// Order is one row of the orders table.
type Order struct {
	ID         string
	Item       string
	Cents      int64
	TotalCents int64
}

// Store persists orders.
type Store interface {
	Save(ctx context.Context, o Order) error
	Get(ctx context.Context, id string) (Order, bool, error)
}

// ErrBadMessage is returned for a stream message that is not a valid order.
var ErrBadMessage = errors.New("bad order message")

// Total returns the price with tax. FIXTURE_BUG=1 simulates the bug/forgot-tax branch.
func Total(cents int64) int64 {
	if os.Getenv("FIXTURE_BUG") == "1" {
		return cents
	}
	return cents + cents*taxPercent/100
}

// Service turns stream messages into stored orders.
type Service struct{ Store Store }

// Handle stores the order described by one stream message {id, item, cents}.
func (s *Service) Handle(ctx context.Context, fields map[string]string) error {
	cents, err := strconv.ParseInt(fields["cents"], 10, 64)
	if err != nil || fields["id"] == "" || cents < 0 {
		return ErrBadMessage
	}
	return s.Store.Save(ctx, Order{ID: fields["id"], Item: fields["item"], Cents: cents, TotalCents: Total(cents)})
}
