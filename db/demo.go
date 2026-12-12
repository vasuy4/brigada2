package db

import (
	"fmt"
	"strconv"
)

func (l *Stand) Prepare() error {
	if _, err := l.sqlFile(club1, "demo/prepare.sql", nil); err != nil {
		return err
	}
	id, err := l.scalar(club1, "SELECT id_training FROM lab.demo_training;", nil)
	if err != nil {
		return err
	}
	if err := l.wait([]node{office}, "SELECT EXISTS (SELECT FROM training WHERE id_training = :'id');",
		"Доставка тестовой тренировки", sqlParams{"id": id}); err != nil {
		return err
	}
	fmt.Printf("Тестовая тренировка %s, клиент 1000001\n", id)
	return nil
}

func (l *Stand) Reset() error {
	_, err := l.sqlFile(club1, "demo/reset.sql", nil)
	return err
}

func (l *Stand) Status(id string) error {
	if n, err := strconv.ParseInt(id, 10, 32); err != nil || n < 1 {
		return fmt.Errorf("укажите положительный числовой ID тренировки")
	}
	for _, club := range []node{club1, office} {
		output, err := l.sqlFile(club, "demo/status.sql", sqlParams{"training_id": id})
		if err != nil {
			return err
		}
		fmt.Printf("=== %s ===\n%s\n", club.name, output)
	}
	return nil
}
