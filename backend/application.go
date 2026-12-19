package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"portfolio/services"

	"github.com/gin-gonic/gin"
)

func Run() {
	gin.SetMode(gin.ReleaseMode)
	if _, err := AuthFromEnv(); err != nil {
		log.Print("Admin login disabled: configure ADMIN_EMAIL, ADMIN_PASSWORD_HASH and JWT_SECRET.")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           NewRouter(services.SendContact),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("Portfolio listening on http://localhost:%s", port)
	log.Fatal(server.ListenAndServe())
}
