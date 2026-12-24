// Ejaab API: the one server used by the mobile, web and admin apps.
package main

import (
	"log"
	"net/http"
	"os"
)

// healthHandler answers "ok" so we can check the server is alive.
//
// Go idea: every handler gets w (where you write the response) and
// r (the incoming request).
func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("ok"))
}

// newRouter connects each URL to the function that handles it.
//
// Go idea: this router is called a "mux". The HTTP method is part of the
// pattern, so "GET /health" does not answer POST requests.
func newRouter() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	return mux
}

func main() {
	// Settings come from environment variables. PORT is optional.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("API running on http://localhost:%s", port)

	// ListenAndServe keeps running until something goes wrong. It then returns
	// the error, and log.Fatal prints it and stops the program.
	log.Fatal(http.ListenAndServe(":"+port, newRouter()))
}
