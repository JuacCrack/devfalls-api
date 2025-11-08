package main

import (
	"DevFallsAPIv2/internal/engine"
	"log"
	"net/http"
)

func InitRouter(mux *http.ServeMux) {
	endpoints, err := engine.LoadEndpoints("config/endpoints.json")
	if err != nil {
		log.Fatalf("Error cargando endpoints: %v", err)
	}

	for _, ep := range endpoints {
		compiled, err := CompileEndpoint(ep)
		if err != nil {
			log.Fatalf("Error compilando endpoint %s %s: %v", ep.Method, ep.Path, err)
		}
		mux.HandleFunc(ep.Path, HandleDynamicCompiled(compiled))
	}

}
