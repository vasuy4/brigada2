BEGIN ISOLATION LEVEL REPEATABLE READ;

DO $$
DECLARE
    tables text[] := ARRAY['club', 'membership_type', 'trainer', 'trainer_certificate',
                           'training_type', 'equipment_type', 'equipment_model'];
    keys text[] := ARRAY['id_club', 'id_membership_type', 'id_trainer', 'id_certificate',
                         'id_training_type', 'id_equipment_type', 'id_model'];
    table_name text;
    snapshot_name text;
    assignments text;
BEGIN
    IF lab.node_id() NOT IN (1, 2) THEN
        RAISE EXCEPTION 'Снимок справочников загружается на узлах клубов';
    END IF;
    PERFORM pg_advisory_xact_lock(202602, 1);

    FOR i IN 1..cardinality(tables) LOOP
        table_name := tables[i];
        snapshot_name := 'snapshot_' || table_name;
        EXECUTE format('CREATE TEMP TABLE %I ON COMMIT DROP AS SELECT * FROM office_data.%I',
                       snapshot_name, table_name);
        SELECT string_agg(format('%1$I = excluded.%1$I', attname), ', ' ORDER BY attnum)
        INTO assignments FROM pg_attribute
        WHERE attrelid = format('public.%I', table_name)::regclass
          AND attnum > 0 AND NOT attisdropped AND attname <> keys[i];
        EXECUTE format(
            'INSERT INTO public.%I AS live SELECT * FROM pg_temp.%I
             ON CONFLICT (%I) DO UPDATE SET %s WHERE live IS DISTINCT FROM excluded',
            table_name, snapshot_name, keys[i], assignments
        );
    END LOOP;

    FOR i IN REVERSE cardinality(tables)..1 LOOP
        EXECUTE format(
            'DELETE FROM public.%I AS live WHERE NOT EXISTS
             (SELECT FROM pg_temp.%I AS snapshot WHERE snapshot.%I = live.%I)',
            tables[i], 'snapshot_' || tables[i], keys[i], keys[i]
        );
    END LOOP;
END
$$;

COMMIT;
