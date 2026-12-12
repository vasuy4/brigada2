SELECT pg_advisory_lock(202602, 2);
SELECT md5(clock_timestamp()::text || random()::text) AS batch_token \gset

BEGIN;
UPDATE club1_data.daily_marker SET batch_token = :'batch_token' WHERE club_id = 1;
UPDATE club2_data.daily_marker SET batch_token = :'batch_token' WHERE club_id = 2;
COMMIT;

BEGIN;
ALTER SUBSCRIPTION sub_office_club1_daily ENABLE;
ALTER SUBSCRIPTION sub_office_club2_daily ENABLE;
COMMIT;

SET fitness.batch_token TO :'batch_token';
DO $$
DECLARE
    deadline timestamptz := clock_timestamp() + interval '50 seconds';
    expected_token text := current_setting('fitness.batch_token');
BEGIN
    WHILE (SELECT count(*) FROM lab.daily_marker WHERE batch_token = expected_token) <> 2
          AND clock_timestamp() < deadline LOOP
        PERFORM pg_sleep(0.25);
    END LOOP;
END
$$;

BEGIN;
ALTER SUBSCRIPTION sub_office_club1_daily DISABLE;
ALTER SUBSCRIPTION sub_office_club2_daily DISABLE;
COMMIT;

DO $$
BEGIN
    IF (SELECT count(*) FROM lab.daily_marker WHERE batch_token = current_setting('fitness.batch_token')) <> 2 THEN
        RAISE EXCEPTION 'ЦО не получил контрольную отметку от обоих клубов';
    END IF;
    IF EXISTS (SELECT FROM visit AS v WHERE NOT EXISTS (
        SELECT FROM membership AS m WHERE m.id_membership = v.id_membership
    )) THEN
        RAISE EXCEPTION 'Ожидается доставка абонементов, связанных с посещениями';
    END IF;
END
$$;
SELECT 'Изменения VISIT и EQUIPMENT получены от обоих клубов' AS result;
