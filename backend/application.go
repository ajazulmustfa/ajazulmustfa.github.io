package main

import (
 "log"
 "net/http"
 "os"
 "time"
 "portfolio/models"
)

func NewApplication() *models.Application {
 port := os.Getenv("PORT")
 if port == "" { port = "8080" }
 app := &models.Application{Port: port, Router: http.NewServeMux()}
 RegisterRoutes(app)
 return app
}

func Run(app *models.Application) {
 server := &http.Server{Addr: ":"+app.Port, Handler: app.Router, ReadHeaderTimeout: 5*time.Second, WriteTimeout: 15*time.Second, IdleTimeout: 60*time.Second}
 log.Fatal(server.ListenAndServe())
}
