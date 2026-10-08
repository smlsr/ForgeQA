package main

import "example.com/orders/internal/api"

func main() {
	_ = api.Serve(":8080")
}
