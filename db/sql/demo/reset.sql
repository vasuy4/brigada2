\pset pager off
BEGIN;

SELECT pg_advisory_xact_lock(4, 1);
DO $$
DECLARE
    training_id integer;
    membership_id integer;
BEGIN
    IF lab.node_id() <> 1 THEN
        RAISE EXCEPTION 'Контрольные данные удаляются на club1';
    END IF;
    IF to_regclass('lab.demo_training') IS NULL THEN
        RETURN;
    END IF;
    DELETE FROM lab.demo_training RETURNING id_training, id_membership INTO training_id, membership_id;
    IF training_id IS NULL THEN
        RETURN;
    END IF;
    DELETE FROM public.training_booking WHERE id_training = training_id;
    DELETE FROM public.training WHERE id_training = training_id;
    DELETE FROM public.membership WHERE id_membership = membership_id;
    RAISE NOTICE 'Удалена контрольная тренировка % и связанные тестовые данные', training_id;
END
$$;

COMMIT;
