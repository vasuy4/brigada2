\pset pager off
BEGIN;

SELECT pg_advisory_xact_lock(4, 1);
DO $$
BEGIN
    IF lab.node_id() <> 1 THEN
        RAISE EXCEPTION 'Контрольные данные готовятся на club1';
    END IF;
END
$$;

CREATE TABLE IF NOT EXISTS lab.demo_training (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    id_training integer NOT NULL REFERENCES public.training,
    id_membership integer REFERENCES public.membership
);

DO $$
DECLARE
    training_id integer;
    membership_id integer;
    demo_date date := (now() AT TIME ZONE 'Europe/Moscow')::date + 1;
BEGIN
    DELETE FROM lab.demo_training AS d USING public.training AS t
    WHERE t.id_training = d.id_training AND (t.starts_at <= now() OR t.status <> 'scheduled');

    IF EXISTS (SELECT FROM lab.demo_training) THEN
        RETURN;
    END IF;

    IF NOT EXISTS (
        SELECT FROM public.membership AS m
        WHERE m.id_client = 1000001 AND lab.can_visit(m.id_membership, 1, demo_date)
    ) THEN
        INSERT INTO public.membership (id_client, id_membership_type, id_purchase_club, start_date, end_date)
        VALUES (1000001, 5, 1, demo_date, demo_date)
        RETURNING id_membership INTO membership_id;
    END IF;

    INSERT INTO public.training (id_club, id_trainer, id_training_type, starts_at, max_participants, status)
    VALUES (1, 1, 1, (demo_date + time '18:00') AT TIME ZONE 'Europe/Moscow', 1, 'scheduled')
    RETURNING id_training INTO training_id;

    INSERT INTO lab.demo_training (id_training, id_membership)
    VALUES (training_id, membership_id);
END
$$;

COMMIT;
