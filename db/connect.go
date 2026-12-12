package db

import (
	"database/sql"
	"fmt"
	"net/url"
	"strconv"

	"github.com/lib/pq"
)

func (l *Stand) OpenClub() (*sql.DB, error) {
	return l.open(club1)
}

func (l *Stand) OpenOffice() (*sql.DB, error) {
	return l.open(office)
}

func (l *Stand) open(n node) (*sql.DB, error) {
	port := strconv.Itoa(n.dockerPort)
	if l.native {
		_, port = l.endpoint(n)
	}
	dsn := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword("postgres", l.password.Admin),
		Host:   "127.0.0.1:" + port,
		Path:   "/fitness",
		RawQuery: url.Values{
			"sslmode":          {"disable"},
			"connect_timeout":  {"3"},
			"application_name": {"fitness_web"},
			"timezone":         {"Europe/Moscow"},
		}.Encode(),
	}
	connector, err := pq.NewConnector(dsn.String())
	if err != nil {
		return nil, fmt.Errorf("%s: не удалось прочитать параметры подключения", n.name)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(5)
	if err := db.PingContext(l.ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", n.name, err)
	}
	return db, nil
}
