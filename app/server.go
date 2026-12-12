package app

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

//go:embed web/*
var webFiles embed.FS

func Serve(ctx context.Context, db, officeDB *sql.DB) error {
	port := os.Getenv("FITNESS_WEB_PORT")
	if port == "" {
		port = "8080"
	}
	if !validPort(port) {
		return fmt.Errorf("FITNESS_WEB_PORT: укажите порт от 1 до 65535")
	}

	app := &application{
		db:        db,
		officeDB:  officeDB,
		templates: template.Must(template.ParseFS(webFiles, "web/*.html")),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/clients", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /clients", app.listClients)
	mux.HandleFunc("GET /clients/{id}/edit", app.editClient)
	mux.HandleFunc("POST /clients/{id}/edit", app.saveClient)
	mux.HandleFunc("GET /reports", app.listReports)
	mux.HandleFunc("GET /reports/{id}", app.showReport)
	mux.HandleFunc("GET /bookings", app.showBookingForm)
	mux.HandleFunc("POST /bookings", app.createBooking)
	mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, webFiles, "web/style.css")
	})

	address := net.JoinHostPort("127.0.0.1", port)
	server := http.Server{
		Addr: address,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != address && r.Host != net.JoinHostPort("localhost", port) {
				http.Error(w, "Допустим только локальный адрес приложения.", http.StatusBadRequest)
				return
			}
			if r.Method == http.MethodPost {
				origin := r.Header.Get("Origin")
				if r.Header.Get("Sec-Fetch-Site") == "cross-site" || (origin != "" && origin != "http://"+r.Host) {
					http.Error(w, "Отправьте форму со страницы приложения.", http.StatusForbidden)
					return
				}
			}
			mux.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       time.Minute,
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	log.Printf("Сеть фитнес-клубов — http://%s", address)
	go func() {
		<-ctx.Done()
		server.Close()
	}()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func validPort(port string) bool {
	number, err := strconv.ParseUint(port, 10, 16)
	return err == nil && number > 0 && strconv.FormatUint(number, 10) == port
}
