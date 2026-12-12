package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type application struct {
	db        *sql.DB
	officeDB  *sql.DB
	templates *template.Template
}

type client struct {
	ID       int32
	FullName string
	Phone    string
	Email    string
}

type page struct {
	Title      string
	View       string
	Search     string
	Clients    []client
	SavedID    int32
	Client     client
	ListURL    string
	Message    string
	PhoneError string
	EmailError string
}

const queryTimeout = 5 * time.Second

var emailPattern = regexp.MustCompile("^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$")

func (a *application) listClients(w http.ResponseWriter, r *http.Request) {
	p := page{Title: "Клиенты", View: "list", Search: strings.TrimSpace(r.URL.Query().Get("q"))}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()

	clients, err := a.findClients(ctx, p.Search)
	if err != nil {
		log.Printf("Чтение списка клиентов: %v", err)
		p.Message = "Не удалось загрузить список клиентов. Проверьте подключение к базе данных и повторите запрос."
		a.render(w, http.StatusServiceUnavailable, p)
		return
	}
	p.Clients = clients
	savedID := parseID(r.URL.Query().Get("saved"))
	for _, c := range clients {
		if c.ID == savedID {
			p.SavedID = savedID
			break
		}
	}
	a.render(w, http.StatusOK, p)
}

func (a *application) findClients(ctx context.Context, search string) ([]client, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT id_client, full_name, phone, email
		FROM public.client
		WHERE deleted_at IS NULL
		  AND ($1 = '' OR strpos(lower(full_name), lower($1)) > 0
		       OR strpos(id_client::text, $1) > 0 OR strpos(phone, $1) > 0
		       OR strpos(lower(email), lower($1)) > 0)
		ORDER BY id_client`, search)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var clients []client
	for rows.Next() {
		var c client
		if err := rows.Scan(&c.ID, &c.FullName, &c.Phone, &c.Email); err != nil {
			return nil, err
		}
		clients = append(clients, c)
	}
	return clients, rows.Err()
}

func (a *application) editClient(w http.ResponseWriter, r *http.Request) {
	p := editPage(r)
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	current, ok := a.loadClient(w, ctx, p)
	if !ok {
		return
	}
	p.Client = current
	a.render(w, http.StatusOK, p)
}

func (a *application) saveClient(w http.ResponseWriter, r *http.Request) {
	p := editPage(r)
	if p.Client.ID == 0 {
		a.missingClient(w, p)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать форму. Откройте карточку клиента и отправьте форму снова.", http.StatusBadRequest)
		return
	}
	p.Client.Phone = r.PostForm.Get("phone")
	p.Client.Email = r.PostForm.Get("email")
	phone := strings.TrimSpace(p.Client.Phone)
	email := strings.TrimSpace(p.Client.Email)
	if phone == "" || !utf8.ValidString(phone) || utf8.RuneCountInString(phone) > 30 || strings.ContainsFunc(phone, unicode.IsControl) {
		p.PhoneError = "Введите телефон длиной до 30 символов."
	}
	if utf8.RuneCountInString(email) > 150 || !emailPattern.MatchString(email) {
		p.EmailError = "Введите адрес в формате name@example.ru длиной до 150 символов."
	}

	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	if p.PhoneError != "" || p.EmailError != "" {
		current, ok := a.loadClient(w, ctx, p)
		if ok {
			p.Client.FullName = current.FullName
			a.render(w, http.StatusUnprocessableEntity, p)
		}
		return
	}

	var savedID int32
	err := a.db.QueryRowContext(ctx, `
		UPDATE public.client
		SET phone = $1, email = $2
		WHERE id_client = $3 AND deleted_at IS NULL
		RETURNING id_client`, phone, email, p.Client.ID).Scan(&savedID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		a.missingClient(w, p)
	case err != nil:
		log.Printf("Сохранение контактов клиента %d: %v", p.Client.ID, err)
		p.Message = "Не удалось сохранить контакты. Проверьте подключение к базе данных и повторите сохранение."
		a.render(w, http.StatusServiceUnavailable, p)
	default:
		http.Redirect(w, r, fmt.Sprintf("/clients?saved=%d", savedID), http.StatusSeeOther)
	}
}

func (a *application) loadClient(w http.ResponseWriter, ctx context.Context, p page) (client, bool) {
	var c client
	if p.Client.ID == 0 {
		a.missingClient(w, p)
		return c, false
	}
	err := a.db.QueryRowContext(ctx, `
		SELECT id_client, full_name, phone, email
		FROM public.client
		WHERE id_client = $1 AND deleted_at IS NULL`, p.Client.ID).Scan(&c.ID, &c.FullName, &c.Phone, &c.Email)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		a.missingClient(w, p)
	case err != nil:
		log.Printf("Чтение карточки клиента %d: %v", p.Client.ID, err)
		if p.PhoneError == "" && p.EmailError == "" {
			p.View = "unavailable"
		}
		p.Message = "Не удалось загрузить карточку клиента. Проверьте подключение к базе данных."
		a.render(w, http.StatusServiceUnavailable, p)
	default:
		return c, true
	}
	return c, false
}

func editPage(r *http.Request) page {
	query := r.URL.Query()
	listURL := "/clients"
	if search := query.Get("q"); search != "" {
		listURL += "?" + url.Values{"q": {search}}.Encode()
	}
	return page{
		Title:   "Редактирование контактов",
		View:    "edit",
		Client:  client{ID: parseID(r.PathValue("id"))},
		ListURL: listURL,
	}
}

func parseID(value string) int32 {
	id, err := strconv.ParseInt(value, 10, 32)
	if err != nil || id < 1 {
		return 0
	}
	return int32(id)
}

func (a *application) missingClient(w http.ResponseWriter, p page) {
	p.Title = "Карточка клиента недоступна"
	p.View = "missing"
	p.Message = "Активная запись клиента не найдена. Вернитесь к списку клиентов."
	a.render(w, http.StatusNotFound, p)
}

func (a *application) render(w http.ResponseWriter, status int, p page) {
	a.renderTemplate(w, status, "page.html", p)
}

func (a *application) renderTemplate(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := a.templates.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("Вывод страницы: %v", err)
	}
}
