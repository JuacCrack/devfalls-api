package main

import (
	"log"
	"net/http"
)

func main() {
	mux := http.NewServeMux()
	InitRouter(mux)

	log.Println("Servidor corriendo en :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatalf("Error: %v", err)
	}
}
