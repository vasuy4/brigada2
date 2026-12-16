package app

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type reportFilter struct {
	Name  string
	Label string
	Type  string
	Value string
}

type reportDefinition struct {
	ID      string
	Title   string
	Source  string
	SQL     string
	Filters []reportFilter
	Headers []string
}

type reportGroup struct {
	Role    string
	Node    string
	Reports []reportDefinition
}

type reportPage struct {
	Report  reportDefinition
	Role    string
	Node    string
	Rows    [][]string
	Message string
}

//go:embed sql/peer_schedule.sql
var peerScheduleSQL string

//go:embed sql/active_memberships.sql
var activeMembershipsSQL string

//go:embed sql/premium_visits.sql
var premiumVisitsSQL string

//go:embed sql/trainer_schedule.sql
var trainerScheduleSQL string

//go:embed sql/training_participants.sql
var participantsSQL string

//go:embed sql/overdue_equipment.sql
var overdueEquipmentSQL string

//go:embed sql/club_visit_totals.sql
var clubVisitTotalsSQL string

//go:embed sql/duplicate_client_emails.sql
var duplicateClientEmailsSQL string

//go:embed sql/cancelled_trainings.sql
var cancelledTrainingsSQL string

const reportDate = "2026-11-21"

var trainingIDFilter = reportFilter{"training", "ID тренировки", "number", "1000002"}

var participantHeaders = []string{"ID записи", "Клиент", "Статус", "Время записи", "Место в очереди"}

var reportGroups = []reportGroup{
	{
		Role: "Клиент",
		Node: "club1",
		Reports: []reportDefinition{
			{
				ID: "1.1", Title: "Расписание клуба 2 на неделю",
				Source:  "Расписание читается напрямую из клуба 2 через peer_data.training (FDW).",
				Filters: []reportFilter{{"date", "Начало недели", "date", reportDate}},
				Headers: []string{"Начало", "Тренировка", "Тренер", "Свободные места"},
				SQL:     peerScheduleSQL,
			},
			{
				ID: "1.2", Title: "Действующие абонементы и доступные клубы",
				Source: "Локальная таблица membership на клубном узле.",
				Filters: []reportFilter{
					{"client", "ID клиента", "number", "1000004"},
					{"date", "Дата проверки", "date", reportDate},
				},
				Headers: []string{"ID абонемента", "Тариф", "Клуб покупки", "Действует до", "Доступные клубы"},
				SQL:     activeMembershipsSQL,
			},
			{
				ID: "1.3", Title: "История посещений Premium-клиента",
				Source:  "Чтение office_data.visit через FDW. Данные в ЦО обновляются при суточном обмене.",
				Filters: []reportFilter{{"client", "ID клиента", "number", "1000001"}},
				Headers: []string{"ID посещения", "Вход", "Выход", "Адрес клуба", "Другой клуб"},
				SQL:     premiumVisitsSQL,
			},
		},
	},
	{
		Role: "Клуб",
		Node: "club1",
		Reports: []reportDefinition{
			{
				ID: "2.1", Title: "Тренировки тренера на неделю",
				Source: "Локальная таблица training в клубе 1.",
				Filters: []reportFilter{
					{"trainer", "ID тренера", "number", "1"},
					{"date", "Начало недели", "date", reportDate},
				},
				Headers: []string{"ID тренировки", "Тренировка", "Начало", "Окончание", "Всего мест", "Свободные места"},
				SQL:     trainerScheduleSQL,
			},
			{
				ID: "2.2", Title: "Участники тренировки и лист ожидания",
				Source:  "Локальные таблицы training_booking и client в клубе 1.",
				Filters: []reportFilter{trainingIDFilter},
				Headers: participantHeaders,
				SQL:     participantsSQL,
			},
			{
				ID: "2.3", Title: "Оборудование с просроченным обслуживанием",
				Source: "Локальная таблица equipment в клубе 1.",
				Filters: []reportFilter{
					{"date", "Дата проверки", "date", reportDate},
					{"days", "Порог в днях", "number", "180"},
				},
				Headers: []string{"Инвентарный номер", "Вид", "Модель", "Состояние", "Обслуживание или покупка", "Дней без обслуживания"},
				SQL:     overdueEquipmentSQL,
			},
		},
	},
	{
		Role: "Администратор ЦО",
		Node: "office",
		Reports: []reportDefinition{
			{
				ID: "3.1", Title: "Посещения по клубам",
				Source:  "Локальная таблица visit в ЦО. Данные обновляются при суточном обмене.",
				Headers: []string{"ID клуба", "Адрес", "Всего посещений", "Незакрытые посещения"},
				SQL:     clubVisitTotalsSQL,
			},
			{
				ID: "3.2", Title: "Пары клиентов с одинаковым email",
				Source:  "Локальная копия client в ЦО. Изменения поступают асинхронно через lab.client_change.",
				Headers: []string{"Email", "ID первого клиента", "Первый клиент", "ID второго клиента", "Второй клиент"},
				SQL:     duplicateClientEmailsSQL,
			},
			{
				ID: "3.3", Title: "Отменённые тренировки и число записей",
				Source:  "Локальные копии training и training_booking в ЦО.",
				Headers: []string{"ID клуба", "ID тренировки", "Тренировка", "Начало", "Всего записей"},
				SQL:     cancelledTrainingsSQL,
			},
			{
				ID: "4.1", Title: "Участники тренировки по данным ЦО",
				Source:  "Локальные копии training_booking и client в ЦО. Записи из клуба поступают асинхронно.",
				Filters: []reportFilter{trainingIDFilter},
				Headers: participantHeaders,
				SQL:     participantsSQL,
			},
		},
	},
}

func (a *application) listReports(w http.ResponseWriter, _ *http.Request) {
	a.renderTemplate(w, http.StatusOK, "reports.html", reportGroups)
}

func (a *application) showReport(w http.ResponseWriter, r *http.Request) {
	for _, group := range reportGroups {
		for _, report := range group.Reports {
			if report.ID == r.PathValue("id") {
				a.runReport(w, r, reportPage{Report: report, Role: group.Role, Node: group.Node})
				return
			}
		}
	}
	http.NotFound(w, r)
}

func (a *application) runReport(w http.ResponseWriter, r *http.Request, view reportPage) {
	view.Report.Filters = append([]reportFilter(nil), view.Report.Filters...)
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		view.Message = "Не удалось прочитать фильтры отчёта. Проверьте параметры запроса."
		a.renderTemplate(w, http.StatusBadRequest, "report.html", view)
		return
	}
	var args []any
	for i := range view.Report.Filters {
		field := &view.Report.Filters[i]
		if query.Has(field.Name) {
			field.Value = strings.ToValidUTF8(query.Get(field.Name), "\uFFFD")
		}
		if view.Message != "" {
			continue
		}
		if len(query[field.Name]) > 1 {
			view.Message = fmt.Sprintf("Укажите одно значение поля «%s».", field.Label)
			continue
		}
		if field.Type == "date" {
			date, err := time.Parse(time.DateOnly, field.Value)
			if err == nil && date.Year() > 0 && date.Format(time.DateOnly) == field.Value {
				args = append(args, field.Value)
				continue
			}
		} else if value := parseID(field.Value); value != 0 {
			args = append(args, value)
			continue
		}
		view.Message = fmt.Sprintf("Проверьте значение поля «%s».", field.Label)
	}
	if view.Message != "" {
		a.renderTemplate(w, http.StatusBadRequest, "report.html", view)
		return
	}

	db := a.db
	if view.Node == "office" {
		db = a.officeDB
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	rows, err := reportRows(ctx, db, view.Report, args)
	if err != nil {
		log.Printf("Отчёт %s (%s): %v", view.Report.ID, view.Node, err)
		view.Message = "Не удалось сформировать отчёт. Проверьте доступность источника данных и повторите запрос."
		a.renderTemplate(w, http.StatusServiceUnavailable, "report.html", view)
		return
	}
	view.Rows = rows
	a.renderTemplate(w, http.StatusOK, "report.html", view)
}

func reportRows(ctx context.Context, db *sql.DB, report reportDefinition, args []any) ([][]string, error) {
	rows, err := db.QueryContext(ctx, report.SQL, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != len(report.Headers) {
		return nil, fmt.Errorf("получено %d колонок, ожидается %d", len(types), len(report.Headers))
	}
	values := make([]any, len(types))
	destinations := make([]any, len(types))
	for i := range values {
		destinations[i] = &values[i]
	}
	var result [][]string
	for rows.Next() {
		if err := rows.Scan(destinations...); err != nil {
			return nil, err
		}
		row := make([]string, len(types))
		for i, value := range values {
			row[i] = formatReportCell(value, types[i].DatabaseTypeName())
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func formatReportCell(value any, dataType string) string {
	switch value := value.(type) {
	case nil:
		return "-"
	case time.Time:
		if dataType == "DATE" {
			return value.Format(time.DateOnly)
		}
		return value.Format("2006-01-02 15:04:05")
	case bool:
		if value {
			return "Да"
		}
		return "Нет"
	case []byte:
		return string(value)
	default:
		return fmt.Sprint(value)
	}
}
