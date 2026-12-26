// Package apidocs shows openapi.yaml as a Swagger page, where the owner can read
// and try every endpoint. It is only for the owner's computer.
package apidocs

import (
	_ "embed"
	"net/http"
)

// Go idea: go:embed copies a file into the program when it is built, so the
// program doesn't need the file later.
//
//go:embed page.html
var page []byte

// AddRoutes connects the page and the contract file that it shows.
func AddRoutes(mux *http.ServeMux, contract []byte) {
	mux.HandleFunc("GET /api/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("GET /api/docs/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Write(contract)
	})
}
