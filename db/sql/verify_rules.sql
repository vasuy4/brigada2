BEGIN;

DO $$
DECLARE
    node_id integer := lab.node_id();
    id_base integer := node_id * 1000000;
BEGIN
    BEGIN
        INSERT INTO visit (id_visit, id_membership, id_club, check_in_at)
        VALUES (id_base + 999, (3 - node_id) * 1000000 + 4, node_id, timestamptz '2026-11-21 08:30+03');
        RAISE EXCEPTION 'Абонемент Basic чужого клуба ошибочно принят';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        UPDATE membership SET end_date = end_date + 1 WHERE id_membership = (3 - node_id) * 1000000 + 1;
        RAISE EXCEPTION 'Реплика абонемента доступна для локального изменения';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    UPDATE training_booking SET status = 'cancelled', cancelled_at = timestamptz '2026-11-21 08:30+03'
    WHERE id_booking = id_base + 3;
    IF NOT EXISTS (SELECT FROM training_booking WHERE id_booking = id_base + 5 AND status = 'confirmed') THEN
        RAISE EXCEPTION 'Ожидающий клиент не получил место после отмены записи';
    END IF;
    IF (SELECT free FROM training WHERE id_training = id_base + 2) <> 0 THEN
        RAISE EXCEPTION 'Счётчик мест изменился после передачи места ожидающему клиенту';
    END IF;
END
$$;

ROLLBACK;
