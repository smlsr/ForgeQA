package api

import "net/http"

func routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/orders/", GetOrder)
	return mux
}

// Serve starts the API.
func Serve(addr string) error {
	return http.ListenAndServe(addr, routes())
}
