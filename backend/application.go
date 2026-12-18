package main

import (
	"log"
	"net/http"
	"os"
	"portfolio/services"
	"time"
)

func Run() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr: ":" + port,
		Handler: NewRouter(services.SendContact),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second,
		WriteTimeout: 20 * time.Second,
		IdleTimeout: 60 * time.Second,
	}

	log.Printf("Portfolio listening on http://localhost:%s", port)
	log.Fatal(server.ListenAndServe())
}
