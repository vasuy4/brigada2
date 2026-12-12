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

const usage = `brigada2 [команда]

Без команды подготавливаются базы данных и запускается веб-приложение.
  check-data  Проверить данные и показать подписки
  verify      Проверить бизнес-правила и репликацию
  queries     Выполнить девять исходных запросов
  sync        Выполнить обмен между узлами
  prepare     Подготовить тестовую тренировку
  status ID   Показать тренировку и записи в клубе и ЦО
  reset       Удалить тестовую тренировку и связанные тестовые данные

`

func main() {
	flag.Usage = func() { fmt.Fprint(flag.CommandLine.Output(), usage) }
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	stand, err := db.New(ctx, ".")
	if err != nil {
		return err
	}
	if len(args) == 0 {
		if err := stand.Initialize(); err != nil {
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
		go stand.Schedule()
		return app.Serve(ctx, club, office)
	}

	if len(args) == 2 && args[0] == "status" {
		return stand.Status(args[1])
	}
	commands := map[string]func() error{
		"check-data": stand.CheckData,
		"verify":     stand.Verify,
		"queries":    stand.Queries,
		"sync":       stand.Sync,
		"prepare":    stand.Prepare,
		"reset":      stand.Reset,
	}
	if len(args) != 1 || commands[args[0]] == nil {
		return fmt.Errorf("Проверьте аргументы команды.\n\n%s", usage)
	}
	return commands[args[0]]()
}
