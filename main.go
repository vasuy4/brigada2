package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"brigada2/app"
	"brigada2/db"
)

const usage = `go run . [--native] [команда]

Без команды запускаются базы данных и веб-приложение.
  up          Запустить только базы и заполнить их
  stop        Остановить базы с сохранением данных
  check-data  Проверить данные и показать подписки
  verify      Проверить бизнес-правила и репликацию
  queries     Выполнить девять исходных запросов
  sync        Выполнить обмен между узлами
  schedule    Запустить суточный обмен отдельным процессом
  prepare     Подготовить тестовую тренировку
  status ID   Показать тренировку и записи в клубе и ЦО
  reset       Удалить тестовую тренировку и связанные тестовые данные

  --native    Использовать локальный PostgreSQL 17 или 18
`

func main() {
	native := flag.Bool("native", false, "Использовать локальный PostgreSQL")
	flag.Usage = func() { fmt.Fprint(flag.CommandLine.Output(), usage) }
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, *native, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, native bool, args []string) error {
	stand, err := db.New(ctx, ".", native)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		if err := stand.Up(); err != nil {
			return err
		}
		if err := stand.Prepare(); err != nil {
			return err
		}
		club, err := stand.OpenClub()
		if err != nil {
			return err
		}
		defer club.Close()
		office, err := stand.OpenOffice()
		if err != nil {
			return err
		}
		defer office.Close()
		return app.Serve(ctx, club, office)
	}

	if len(args) == 2 && args[0] == "status" {
		return stand.Status(args[1])
	}
	commands := map[string]func() error{
		"up":         stand.Up,
		"stop":       stand.Stop,
		"check-data": stand.CheckData,
		"verify":     stand.Verify,
		"queries":    stand.Queries,
		"sync":       stand.Sync,
		"schedule":   stand.Schedule,
		"prepare":    stand.Prepare,
		"reset":      stand.Reset,
	}
	if len(args) != 1 || commands[args[0]] == nil {
		return fmt.Errorf("Проверьте аргументы команды.\n\n%s", usage)
	}
	return commands[args[0]]()
}
