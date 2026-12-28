package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"portfolio/career"
	"portfolio/database"
	"portfolio/services"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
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

	pool := openSavedJobsDatabase()
	if pool != nil {
		defer pool.Close()
	}

	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	careerService := career.New(pool)
	go careerService.RunWorker(workerCtx)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           newRouterWithWorkspaces(workerCtx, services.SendContact, pool, careerService, true),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      40 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("Portfolio listening on http://localhost:%s", port)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		if pool != nil {
			pool.Close()
		}
		log.Fatal("Portfolio server stopped unexpectedly")
	}
}

func openSavedJobsDatabase() *pgxpool.Pool {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Print("Saved jobs disabled: configure DATABASE_URL.")
		return nil
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, databaseURL)
	if err != nil {
		log.Print("Saved jobs disabled: database connection failed.")
		return nil
	}
	if err := database.Migrate(ctx, pool); err != nil {
		pool.Close()
		log.Print("Saved jobs disabled: database migration failed.")
		return nil
	}
	log.Print("Saved jobs database ready.")
	return pool
}
