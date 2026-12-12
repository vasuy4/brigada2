\set ON_ERROR_STOP on
BEGIN;
SET LOCAL TIME ZONE 'Europe/Moscow';

CREATE SCHEMA lab;
CREATE EXTENSION postgres_fdw;

CREATE TABLE club (
    id_club integer PRIMARY KEY,
    address varchar(200) NOT NULL,
    max_capacity integer NOT NULL CHECK (max_capacity > 0),
    opening_time time NOT NULL,
    closing_time time NOT NULL CHECK (closing_time > opening_time),
    phone varchar(30) NOT NULL UNIQUE,
    email varchar(150) NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE membership_type (
    id_membership_type integer PRIMARY KEY,
    name varchar(100) NOT NULL UNIQUE,
    duration_days integer NOT NULL CHECK (duration_days > 0),
    price numeric(10, 2) NOT NULL CHECK (price >= 0),
    allows_other_clubs boolean NOT NULL,
    description varchar(255)
);

CREATE TABLE trainer (
    id_trainer integer PRIMARY KEY,
    full_name varchar(150) NOT NULL,
    work_format varchar(20) NOT NULL,
    birth_date date NOT NULL,
    phone varchar(30) NOT NULL,
    email varchar(150) NOT NULL,
    hired_at date NOT NULL,
    gender varchar(20) NOT NULL,
    career_start_date date NOT NULL CHECK (career_start_date >= birth_date AND career_start_date <= hired_at)
);

CREATE TABLE trainer_certificate (
    id_certificate integer PRIMARY KEY,
    id_trainer integer NOT NULL REFERENCES trainer,
    title varchar(200) NOT NULL,
    issued_at date NOT NULL,
    document_number varchar(50) UNIQUE
);

CREATE TABLE training_type (
    id_training_type integer PRIMARY KEY,
    name varchar(100) NOT NULL UNIQUE,
    duration integer NOT NULL CHECK (duration > 0),
    description text
);

CREATE TABLE equipment_type (
    id_equipment_type integer PRIMARY KEY,
    name varchar(100) NOT NULL UNIQUE
);

CREATE TABLE equipment_model (
    id_model integer PRIMARY KEY,
    id_equipment_type integer NOT NULL REFERENCES equipment_type,
    model_name varchar(100) NOT NULL
);

CREATE FUNCTION lab.node_id() RETURNS integer LANGUAGE sql STABLE AS $$
    SELECT current_setting('fitness.node_id')::integer
$$;

CREATE SEQUENCE lab.client_id_seq;
CREATE SEQUENCE lab.membership_id_seq;
CREATE SEQUENCE lab.training_id_seq;
CREATE SEQUENCE lab.booking_id_seq;
CREATE SEQUENCE lab.visit_id_seq;
CREATE SEQUENCE lab.equipment_id_seq;

CREATE TABLE client (
    id_client integer PRIMARY KEY DEFAULT nextval('lab.client_id_seq'),
    full_name varchar(150) NOT NULL,
    phone varchar(30) NOT NULL,
    email varchar(150) NOT NULL,
    birth_date date,
    gender varchar(20) NOT NULL,
    registered_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,
    last_writer_node_id integer NOT NULL DEFAULT lab.node_id()
);

CREATE TABLE membership (
    id_membership integer PRIMARY KEY DEFAULT nextval('lab.membership_id_seq'),
    id_client integer NOT NULL REFERENCES client,
    id_membership_type integer NOT NULL REFERENCES membership_type,
    id_purchase_club integer NOT NULL REFERENCES club,
    start_date date NOT NULL,
    end_date date NOT NULL CHECK (end_date >= start_date)
);

CREATE TABLE training (
    id_training integer PRIMARY KEY DEFAULT nextval('lab.training_id_seq'),
    id_club integer NOT NULL REFERENCES club,
    id_trainer integer NOT NULL REFERENCES trainer,
    id_training_type integer NOT NULL REFERENCES training_type,
    starts_at timestamptz NOT NULL,
    max_participants integer NOT NULL CHECK (max_participants > 0),
    status varchar(30) NOT NULL CHECK (status IN ('scheduled', 'completed', 'cancelled')),
    free integer NOT NULL CHECK (free BETWEEN 0 AND max_participants)
);

CREATE TABLE training_booking (
    id_booking integer PRIMARY KEY DEFAULT nextval('lab.booking_id_seq'),
    id_client integer NOT NULL REFERENCES client,
    id_training integer NOT NULL REFERENCES training,
    status varchar(30) NOT NULL CHECK (status IN ('confirmed', 'waiting', 'cancelled')),
    booking_time timestamptz NOT NULL DEFAULT now(),
    cancelled_at timestamptz,
    CHECK ((status = 'cancelled') = (cancelled_at IS NOT NULL)),
    CHECK (cancelled_at >= booking_time)
);

CREATE UNIQUE INDEX training_booking_active_client
    ON training_booking (id_training, id_client) WHERE status IN ('confirmed', 'waiting');
CREATE INDEX training_booking_waiting
    ON training_booking (id_training, booking_time, id_booking) WHERE status = 'waiting';
CREATE INDEX membership_client ON membership (id_client);
CREATE INDEX training_club_time ON training (id_club, starts_at);
CREATE INDEX training_trainer_time ON training (id_trainer, starts_at);

CREATE TABLE visit (
    id_visit integer PRIMARY KEY DEFAULT nextval('lab.visit_id_seq'),
    id_membership integer NOT NULL REFERENCES membership,
    id_club integer NOT NULL REFERENCES club,
    check_in_at timestamptz NOT NULL,
    check_out_at timestamptz CHECK (check_out_at > check_in_at)
);
CREATE INDEX visit_membership ON visit (id_membership);
CREATE INDEX visit_club_time ON visit (id_club, check_in_at);

CREATE TABLE equipment (
    id_equipment integer PRIMARY KEY DEFAULT nextval('lab.equipment_id_seq'),
    id_club integer NOT NULL REFERENCES club,
    id_model integer NOT NULL REFERENCES equipment_model,
    status varchar(30) NOT NULL CHECK (status IN ('operational', 'maintenance', 'out_of_service')),
    inventory_number varchar(30) NOT NULL UNIQUE,
    purchased_at date,
    last_service_at date,
    description varchar(255),
    CHECK (last_service_at >= purchased_at)
);

CREATE TABLE lab.client_change (
    origin_node_id integer NOT NULL,
    change_id bigint GENERATED ALWAYS AS IDENTITY,
    row_data jsonb NOT NULL,
    PRIMARY KEY (origin_node_id, change_id)
);

CREATE TABLE lab.daily_marker (
    club_id integer PRIMARY KEY,
    batch_token text NOT NULL
);

CREATE TABLE lab.seed_step (name text PRIMARY KEY);

CREATE FUNCTION lab.guard_fragment() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    row_before jsonb;
    row_after jsonb;
    item_id integer;
    club_id integer;
    owner_column text := TG_ARGV[1];
BEGIN
    IF TG_OP <> 'INSERT' THEN
        row_before := to_jsonb(OLD);
    END IF;
    IF TG_OP <> 'DELETE' THEN
        row_after := to_jsonb(NEW);
    END IF;
    item_id := (coalesce(row_before, row_after) ->> TG_ARGV[0])::integer;
    IF owner_column = 'id_training' THEN
        SELECT id_club INTO club_id FROM training
        WHERE id_training = (coalesce(row_before, row_after) ->> owner_column)::integer;
    ELSE
        club_id := (coalesce(row_before, row_after) ->> owner_column)::integer;
    END IF;
    IF club_id IS DISTINCT FROM lab.node_id() OR item_id / 1000000 <> lab.node_id() THEN
        RAISE EXCEPTION 'Таблица %, запись % принадлежит другому узлу', TG_TABLE_NAME, item_id
            USING ERRCODE = 'check_violation';
    END IF;
    IF TG_OP = 'UPDATE' AND (
        row_after -> TG_ARGV[0] IS DISTINCT FROM row_before -> TG_ARGV[0]
        OR row_after -> owner_column IS DISTINCT FROM row_before -> owner_column
    ) THEN
        RAISE EXCEPTION 'Нельзя изменить идентификатор или владельца записи в %', TG_TABLE_NAME
            USING ERRCODE = 'check_violation';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER a_guard_fragment BEFORE INSERT OR UPDATE OR DELETE ON membership
    FOR EACH ROW EXECUTE FUNCTION lab.guard_fragment('id_membership', 'id_purchase_club');
CREATE TRIGGER a_guard_fragment BEFORE INSERT OR UPDATE OR DELETE ON training
    FOR EACH ROW EXECUTE FUNCTION lab.guard_fragment('id_training', 'id_club');
CREATE TRIGGER a_guard_fragment BEFORE INSERT OR UPDATE OR DELETE ON training_booking
    FOR EACH ROW EXECUTE FUNCTION lab.guard_fragment('id_booking', 'id_training');
CREATE TRIGGER a_guard_fragment BEFORE INSERT OR UPDATE OR DELETE ON visit
    FOR EACH ROW EXECUTE FUNCTION lab.guard_fragment('id_visit', 'id_club');
CREATE TRIGGER a_guard_fragment BEFORE INSERT OR UPDATE OR DELETE ON equipment
    FOR EACH ROW EXECUTE FUNCTION lab.guard_fragment('id_equipment', 'id_club');

CREATE FUNCTION lab.stamp_client() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'Для удаления клиента используйте deleted_at';
    ELSIF TG_OP = 'INSERT' THEN
        IF NEW.id_client / 1000000 <> lab.node_id() THEN
            RAISE EXCEPTION 'Идентификатор клиента вне диапазона узла' USING ERRCODE = 'check_violation';
        END IF;
        NEW.updated_at := clock_timestamp();
    ELSE
        IF NEW.id_client <> OLD.id_client THEN
            RAISE EXCEPTION 'Идентификатор клиента неизменяем' USING ERRCODE = 'check_violation';
        END IF;
        NEW.updated_at := greatest(clock_timestamp(), OLD.updated_at + interval '1 microsecond');
    END IF;
    NEW.last_writer_node_id := lab.node_id();
    RETURN NEW;
END
$$;
CREATE TRIGGER trg_client_stamp BEFORE INSERT OR UPDATE OR DELETE ON client
    FOR EACH ROW EXECUTE FUNCTION lab.stamp_client();

CREATE FUNCTION lab.record_client_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO lab.client_change (origin_node_id, row_data) VALUES (lab.node_id(), to_jsonb(NEW));
    RETURN NEW;
END
$$;
CREATE TRIGGER record_client_change AFTER INSERT OR UPDATE ON client
    FOR EACH ROW EXECUTE FUNCTION lab.record_client_change();

CREATE FUNCTION lab.apply_client_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO public.client AS current_row
    SELECT incoming.* FROM jsonb_populate_record(NULL::public.client, NEW.row_data) AS incoming
    ON CONFLICT (id_client) DO UPDATE SET
        full_name = excluded.full_name,
        phone = excluded.phone,
        email = excluded.email,
        birth_date = excluded.birth_date,
        gender = excluded.gender,
        registered_at = excluded.registered_at,
        updated_at = excluded.updated_at,
        deleted_at = excluded.deleted_at,
        last_writer_node_id = excluded.last_writer_node_id
    WHERE (excluded.updated_at, excluded.last_writer_node_id)
        > (current_row.updated_at, current_row.last_writer_node_id);
    RETURN NEW;
END
$$;
CREATE TRIGGER apply_client_change AFTER INSERT ON lab.client_change
    FOR EACH ROW EXECUTE FUNCTION lab.apply_client_change();
ALTER TABLE lab.client_change ENABLE REPLICA TRIGGER apply_client_change;

CREATE FUNCTION lab.can_visit(membership_id integer, club_id integer, visit_day date)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT EXISTS (
        SELECT 1 FROM membership AS m JOIN membership_type AS mt USING (id_membership_type)
        WHERE m.id_membership = membership_id
          AND visit_day BETWEEN m.start_date AND m.end_date
          AND (mt.allows_other_clubs OR m.id_purchase_club = club_id)
    )
$$;

CREATE FUNCTION lab.check_visit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT lab.can_visit(NEW.id_membership, NEW.id_club, (NEW.check_in_at AT TIME ZONE 'Europe/Moscow')::date) THEN
        RAISE EXCEPTION 'Абонемент % не даёт доступа в клуб % на дату посещения', NEW.id_membership, NEW.id_club
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER trg_visit_check BEFORE INSERT OR UPDATE OF id_membership, check_in_at ON visit
    FOR EACH ROW EXECUTE FUNCTION lab.check_visit();

CREATE FUNCTION lab.init_training_free() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.free := NEW.max_participants;
    RETURN NEW;
END
$$;
CREATE TRIGGER trg_training_init_free BEFORE INSERT ON training
    FOR EACH ROW EXECUTE FUNCTION lab.init_training_free();

CREATE FUNCTION lab.create_booking() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    selected_training training%ROWTYPE;
BEGIN
    SELECT * INTO STRICT selected_training FROM training
    WHERE id_training = NEW.id_training FOR UPDATE;
    IF selected_training.status = 'cancelled' OR NEW.booking_time >= selected_training.starts_at THEN
        RAISE EXCEPTION 'Тренировка % недоступна для записи', NEW.id_training USING ERRCODE = 'check_violation';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM membership AS m JOIN client AS c USING (id_client)
        WHERE m.id_client = NEW.id_client AND c.deleted_at IS NULL
          AND lab.can_visit(m.id_membership, selected_training.id_club,
                            (selected_training.starts_at AT TIME ZONE 'Europe/Moscow')::date)
    ) THEN
        RAISE EXCEPTION 'У клиента % нет абонемента для тренировки %', NEW.id_client, NEW.id_training
            USING ERRCODE = 'check_violation';
    END IF;
    UPDATE training SET free = free - 1 WHERE id_training = NEW.id_training AND free > 0;
    NEW.status := CASE WHEN FOUND THEN 'confirmed' ELSE 'waiting' END;
    NEW.cancelled_at := NULL;
    RETURN NEW;
END
$$;
CREATE TRIGGER trg_booking_create BEFORE INSERT ON training_booking
    FOR EACH ROW EXECUTE FUNCTION lab.create_booking();

CREATE FUNCTION lab.handle_booking_cancel() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    training_status varchar(30);
BEGIN
    SELECT status INTO STRICT training_status FROM training
    WHERE id_training = NEW.id_training FOR UPDATE;
    IF training_status = 'cancelled' THEN
        RETURN NEW;
    END IF;
    UPDATE training_booking SET status = 'confirmed'
    WHERE id_booking = (
        SELECT id_booking FROM training_booking
        WHERE id_training = NEW.id_training AND status = 'waiting'
        ORDER BY booking_time, id_booking LIMIT 1
    );
    IF NOT FOUND THEN
        UPDATE training SET free = free + 1 WHERE id_training = NEW.id_training;
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER trg_booking_cancel AFTER UPDATE OF status ON training_booking
    FOR EACH ROW WHEN (OLD.status = 'confirmed' AND NEW.status = 'cancelled')
    EXECUTE FUNCTION lab.handle_booking_cancel();

CREATE FUNCTION lab.cancel_training_bookings() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE training_booking SET status = 'cancelled', cancelled_at = greatest(clock_timestamp(), booking_time)
    WHERE id_training = NEW.id_training AND status IN ('confirmed', 'waiting');
    UPDATE training SET free = max_participants WHERE id_training = NEW.id_training;
    RETURN NEW;
END
$$;
CREATE TRIGGER trg_cancel_bookings AFTER UPDATE OF status ON training
    FOR EACH ROW WHEN (NEW.status = 'cancelled' AND OLD.status <> 'cancelled')
    EXECUTE FUNCTION lab.cancel_training_bookings();

COMMIT;
