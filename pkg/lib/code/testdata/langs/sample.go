package sample

import (
	"fmt"

	"example.com/svc/pkg/common"
)

// Store reads orders.
type Store interface {
	Get(id string) string
}

// Order is one order.
type Order struct{ ID string }

func Total(c int) int {
	return helper(c)
}

func helper(c int) int {
	fmt.Sprint(common.Name)
	return c + 1
}

func (o *Order) Price() int {
	return Total(1)
}
