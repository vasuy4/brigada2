package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

type bookingTraining struct {
	ID       int32
	Name     string
	StartsAt string
	Free     int
}

type bookingReceipt struct {
	ID         int32
	TrainingID int32
	Status     string
}

type bookingPage struct {
	ClientID   string
	TrainingID int32
	Trainings  []bookingTraining
	Receipt    *bookingReceipt
	Message    string
}

func (a *application) showBookingForm(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	view := bookingPage{ClientID: query.Get("client"), TrainingID: parseID(query.Get("training"))}
	bookingID := parseID(query.Get("booking"))
	switch {
	case err != nil:
		view.Message = "Не удалось прочитать параметры записи. Откройте форму записи заново."
	case query.Has("client") && (len(query["client"]) != 1 || parseID(view.ClientID) == 0):
		view.Message = "Укажите один корректный ID клиента."
	case query.Has("training") && (len(query["training"]) != 1 || view.TrainingID == 0):
		view.Message = "Укажите один корректный ID тренировки."
	case query.Has("booking") && (len(query["booking"]) != 1 || bookingID == 0):
		view.Message = "Укажите один корректный номер записи."
	}
	if view.Message != "" {
		a.renderTemplate(w, http.StatusBadRequest, "bookings.html", view)
		return
	}
	if !query.Has("booking") {
		a.renderBooking(w, r, http.StatusOK, view)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	receipt := bookingReceipt{ID: bookingID}
	err = a.db.QueryRowContext(ctx, `
		SELECT b.id_training, b.status
		FROM public.training_booking AS b
		JOIN public.training AS t USING (id_training)
		WHERE b.id_booking = $1 AND t.id_club = 1`, receipt.ID).Scan(&receipt.TrainingID, &receipt.Status)
	if errors.Is(err, sql.ErrNoRows) {
		view.Message = "Запись не найдена."
		a.renderBooking(w, r, http.StatusNotFound, view)
		return
	}
	if err != nil {
		log.Printf("Чтение записи %d: %v", receipt.ID, err)
		view.Message = "Не удалось получить подтверждение записи. Проверьте подключение и обновите страницу."
		a.renderTemplate(w, http.StatusServiceUnavailable, "bookings.html", view)
		return
	}
	view.Receipt = &receipt
	a.renderTemplate(w, http.StatusOK, "bookings.html", view)
}

func (a *application) createBooking(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать форму записи.", http.StatusBadRequest)
		return
	}
	view := bookingPage{
		ClientID:   strings.ToValidUTF8(r.PostForm.Get("client"), "\uFFFD"),
		TrainingID: parseID(r.PostForm.Get("training")),
	}
	clientID := parseID(view.ClientID)
	switch {
	case len(r.PostForm["client"]) != 1 || clientID == 0:
		view.Message = "Укажите один корректный ID клиента."
	case len(r.PostForm["training"]) != 1 || view.TrainingID == 0:
		view.Message = "Выберите одну тренировку из списка."
	}
	if view.Message != "" {
		a.renderBooking(w, r, http.StatusBadRequest, view)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()

	var bookingID int32
	err := a.db.QueryRowContext(ctx, `
		INSERT INTO public.training_booking (id_client, id_training)
		SELECT $1, id_training
		FROM public.training
		WHERE id_training = $2 AND id_club = 1 AND lab.node_id() = 1
		  AND status = 'scheduled' AND starts_at > clock_timestamp()
		FOR UPDATE
		RETURNING id_booking`, clientID, view.TrainingID).Scan(&bookingID)
	if err == nil {
		http.Redirect(w, r, "/bookings?booking="+strconv.Itoa(int(bookingID)), http.StatusSeeOther)
		return
	}

	var dbError *pq.Error
	status := http.StatusUnprocessableEntity
	switch {
	case errors.Is(err, sql.ErrNoRows):
		view.Message = "Тренировка недоступна для записи. Выберите другую тренировку."
	case errors.As(err, &dbError) && dbError.Constraint == "training_booking_active_client":
		status = http.StatusConflict
		view.Message = "У клиента уже есть активная запись на эту тренировку."
	case dbError != nil && dbError.Code == "23514":
		view.Message = "Запись отклонена. Проверьте ID клиента и убедитесь, что его абонемент действует в клубе 1 на дату тренировки."
	default:
		log.Printf("Запись клиента %d на тренировку %d: %v", clientID, view.TrainingID, err)
		view.Message = "Не удалось сохранить запись. Проверьте подключение и откройте форму снова."
		a.renderTemplate(w, http.StatusServiceUnavailable, "bookings.html", view)
		return
	}
	a.renderBooking(w, r, status, view)
}

func (a *application) renderBooking(w http.ResponseWriter, r *http.Request, status int, view bookingPage) {
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	trainings, err := a.upcomingTrainings(ctx)
	if err != nil {
		log.Printf("Чтение тренировок клуба 1: %v", err)
		if view.Message == "" {
			view.Message = "Не удалось загрузить тренировки. Проверьте подключение и обновите страницу."
		}
		status = http.StatusServiceUnavailable
	}
	view.Trainings = trainings
	a.renderTemplate(w, status, "bookings.html", view)
}

func (a *application) upcomingTrainings(ctx context.Context) ([]bookingTraining, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT t.id_training, tt.name, t.starts_at, t.free
		FROM public.training AS t
		JOIN public.training_type AS tt USING (id_training_type)
		WHERE t.id_club = 1 AND t.status = 'scheduled' AND t.starts_at > now()
		ORDER BY t.starts_at, t.id_training`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var trainings []bookingTraining
	for rows.Next() {
		var training bookingTraining
		var startsAt time.Time
		if err := rows.Scan(&training.ID, &training.Name, &startsAt, &training.Free); err != nil {
			return nil, fmt.Errorf("чтение строки тренировки: %w", err)
		}
		training.StartsAt = startsAt.Format("2006-01-02 15:04")
		trainings = append(trainings, training)
	}
	return trainings, rows.Err()
}
