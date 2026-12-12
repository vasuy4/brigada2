package db

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

func (l *Stand) Verify() error {
	if err := l.CheckData(); err != nil {
		return err
	}
	for _, club := range clubs {
		if _, err := l.sqlFile(club, "verify_rules.sql", nil); err != nil {
			return err
		}
	}
	fmt.Println("OK: проверены доступ по Basic, владение абонементом и очередь тренировок")
	if err := l.verifyClientConflict(); err != nil {
		return err
	}
	if err := l.verifyReplication(); err != nil {
		return err
	}
	if err := l.verifyDailyReplication(); err != nil {
		return err
	}
	return l.CheckData()
}

func (l *Stand) forCleanup() *Stand {
	cleanup := *l
	cleanup.ctx = context.WithoutCancel(l.ctx)
	return &cleanup
}

func (l *Stand) setClubSubscriptions(action string) error {
	var result error
	for _, link := range [][2]node{{club1, club2}, {club2, club1}} {
		target, source := link[0], link[1]
		statement := fmt.Sprintf("ALTER SUBSCRIPTION sub_%s_%s %s;", target.name, source.name, action)
		result = errors.Join(result, l.execSQL(target, statement, nil))
	}
	return result
}

func (l *Stand) verifyClientConflict() (result error) {
	const readEmail = "SELECT to_json(email) FROM client WHERE id_client = 1000045;"
	const updateEmail = "UPDATE client SET email = (:'email'::jsonb #>> '{}') WHERE id_client = 1000045;"
	original, err := l.scalar(club1, readEmail, nil)
	if err != nil {
		return err
	}
	if original == "" {
		return fmt.Errorf("club1: отсутствует тестовый клиент 1000045")
	}
	token, err := randomHex(6)
	if err != nil {
		return err
	}
	defer func() {
		cleanup := l.forCleanup()
		restoreRoutes := cleanup.setClubSubscriptions("ENABLE")
		params := sqlParams{"email": original}
		restoreEmail := cleanup.execSQL(club1, updateEmail, params)
		result = errors.Join(result, restoreRoutes, restoreEmail)
		if restoreRoutes == nil && restoreEmail == nil {
			result = errors.Join(result, cleanup.wait(nodes, `
				SELECT email = (:'email'::jsonb #>> '{}') FROM client WHERE id_client = 1000045;
			`, "Восстановление клиента", params))
		}
	}()

	if err := l.setClubSubscriptions("DISABLE"); err != nil {
		return err
	}
	if err := l.execSQL(club1, updateEmail, sqlParams{"email": `"left-` + token + `@fitness.test"`}); err != nil {
		return err
	}
	right := sqlParams{"email": `"right-` + token + `@fitness.test"`}
	if err := l.execSQL(club2, updateEmail, right); err != nil {
		return err
	}
	if err := l.setClubSubscriptions("ENABLE"); err != nil {
		return err
	}
	if err := l.wait(nodes, `
		SELECT email = (:'email'::jsonb #>> '{}') AND last_writer_node_id = 2
		FROM client WHERE id_client = 1000045;
	`, "Сходимость версий клиента", right); err != nil {
		return err
	}
	fmt.Println("OK: два клуба изменили одного клиента, победившая версия одинакова на трёх узлах")
	return nil
}

func (l *Stand) verifyReplication() (result error) {
	trainingStart, err := l.scalar(club1, "SELECT starts_at::text FROM training WHERE id_training = 1000003;", nil)
	if err != nil {
		return err
	}
	membershipEnd, err := l.scalar(club1, "SELECT end_date::text FROM membership WHERE id_membership = 1000001;", nil)
	if err != nil {
		return err
	}
	if trainingStart == "" || membershipEnd == "" {
		return fmt.Errorf("club1: отсутствует тестовая тренировка 1000003 или абонемент 1000001")
	}
	params := sqlParams{"training_start": trainingStart, "membership_end": membershipEnd}
	membershipReplicas := []node{office, club2}
	trainingReplicas := []node{office}
	defer func() {
		cleanup := l.forCleanup()
		if err := cleanup.execSQL(club1, `
			BEGIN;
			UPDATE training SET starts_at = :'training_start'::timestamptz WHERE id_training = 1000003;
			UPDATE membership SET end_date = :'membership_end'::date WHERE id_membership = 1000001;
			COMMIT;
		`, params); err != nil {
			result = errors.Join(result, err)
			return
		}
		result = errors.Join(result,
			cleanup.wait(membershipReplicas, `
				SELECT end_date = :'membership_end'::date FROM membership WHERE id_membership = 1000001;
			`, "Восстановление абонемента", params),
			cleanup.wait(trainingReplicas, `
				SELECT starts_at = :'training_start'::timestamptz FROM training WHERE id_training = 1000003;
			`, "Восстановление тренировки", params),
		)
	}()

	if err := l.execSQL(club1, "UPDATE membership SET end_date = end_date + 1 WHERE id_membership = 1000001;", nil); err != nil {
		return err
	}
	if err := l.wait(membershipReplicas, `
		SELECT end_date = :'membership_end'::date + 1 FROM membership WHERE id_membership = 1000001;
	`, "Изменение абонемента", params); err != nil {
		return err
	}
	if err := l.execSQL(club1, "UPDATE training SET starts_at = starts_at + interval '1 minute' WHERE id_training = 1000003;", nil); err != nil {
		return err
	}
	if err := l.wait(trainingReplicas, `
		SELECT starts_at = :'training_start'::timestamptz + interval '1 minute' FROM training WHERE id_training = 1000003;
	`, "Изменение тренировки", params); err != nil {
		return err
	}
	fmt.Println("OK: абонемент дошёл до второго клуба и ЦО, тренировка дошла до ЦО")
	return nil
}

func (l *Stand) verifyDailyReplication() (result error) {
	const updateAddress = "UPDATE club SET address = (:'address'::jsonb #>> '{}') WHERE id_club = 30;"
	address, err := l.scalar(office, "SELECT to_json(address) FROM club WHERE id_club = 30;", nil)
	if err != nil {
		return err
	}
	if address == "" {
		return fmt.Errorf("office: отсутствует тестовый клуб 30")
	}
	token, err := randomHex(6)
	if err != nil {
		return err
	}
	fixtures := make(map[node]sqlParams, len(clubs))
	for _, club := range clubs {
		params := sqlParams{
			"equipment": strconv.Itoa(club.id*1000000 + 1),
			"visit":     strconv.Itoa(club.id*1000000 + 14),
			"marker":    "rollup-" + token,
		}
		original, err := l.scalar(club, `
			SELECT json_build_object('description', e.description, 'check_out_at', v.check_out_at)
			FROM equipment AS e CROSS JOIN visit AS v
			WHERE e.id_equipment = :'equipment'::int AND v.id_visit = :'visit'::int;
		`, params)
		if err != nil {
			return err
		}
		if original == "" {
			return fmt.Errorf("%s: отсутствует тестовое посещение %s или оборудование %s", club.name, params["visit"], params["equipment"])
		}
		params["original"] = original
		fixtures[club] = params
	}
	defer func() {
		cleanup := l.forCleanup()
		result = errors.Join(result, cleanup.execSQL(office, updateAddress, sqlParams{"address": address}))
		for _, club := range clubs {
			result = errors.Join(result, cleanup.execSQL(club, `
				BEGIN;
				UPDATE equipment SET description = (:'original'::jsonb ->> 'description')
				WHERE id_equipment = :'equipment'::int;
				UPDATE visit SET check_out_at = (:'original'::jsonb ->> 'check_out_at')::timestamptz
				WHERE id_visit = :'visit'::int;
				COMMIT;
			`, fixtures[club]))
		}
		result = errors.Join(result, cleanup.Sync())
	}()

	snapshot := sqlParams{"address": `"Проверка снимка ` + token + `"`}
	if err := l.execSQL(office, updateAddress, snapshot); err != nil {
		return err
	}
	for _, club := range clubs {
		params := fixtures[club]
		if err := l.execSQL(club, `
			BEGIN;
			UPDATE equipment SET description = :'marker' WHERE id_equipment = :'equipment'::int;
			UPDATE visit SET check_out_at = check_in_at + interval '75 minutes' WHERE id_visit = :'visit'::int;
			COMMIT;
		`, params); err != nil {
			return err
		}
		arrived, err := l.scalar(office, `
			SELECT description = :'marker' FROM equipment WHERE id_equipment = :'equipment'::int;
		`, params)
		if err != nil {
			return err
		}
		if arrived == "t" {
			return fmt.Errorf("%s: изменение оборудования появилось в ЦО до суточного обмена", club.name)
		}
	}
	if err := l.Sync(); err != nil {
		return err
	}
	if err := l.wait(clubs, `
		SELECT address = (:'address'::jsonb #>> '{}') FROM club WHERE id_club = 30;
	`, "Снимок справочника", snapshot); err != nil {
		return err
	}
	for _, club := range clubs {
		if err := l.wait([]node{office}, `
			SELECT e.description = :'marker' AND v.check_out_at = v.check_in_at + interval '75 minutes'
			FROM equipment AS e CROSS JOIN visit AS v
			WHERE e.id_equipment = :'equipment'::int AND v.id_visit = :'visit'::int;
		`, "Суточная консолидация из "+club.name, fixtures[club]); err != nil {
			return err
		}
	}
	fmt.Println("OK: справочник обновился в обоих клубах, изменения посещений и оборудования из обоих клубов дошли до ЦО")
	return nil
}
