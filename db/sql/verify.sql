\pset pager off

DO $$
DECLARE
    node_id integer := lab.node_id();
    fragments integer := CASE WHEN node_id = 3 THEN 2 ELSE 1 END;
BEGIN
    IF (SELECT count(*) FROM club) < 30 OR (SELECT count(*) FROM membership_type) < 30
        OR (SELECT count(*) FROM trainer) < 30 OR (SELECT count(*) FROM trainer_certificate) < 30
        OR (SELECT count(*) FROM training_type) < 30 OR (SELECT count(*) FROM equipment_type) < 30
        OR (SELECT count(*) FROM equipment_model) < 30 THEN
        RAISE EXCEPTION 'Не все справочники загружены в требуемом объёме';
    END IF;
    IF (SELECT count(*) FROM client) < 90 OR (SELECT count(*) FROM membership) < 111
        OR (SELECT count(DISTINCT id_purchase_club) FROM membership) <> 2 THEN
        RAISE EXCEPTION 'Не все клиенты и абонементы получены';
    END IF;
    IF (SELECT count(*) FROM training) < 36 * fragments
        OR (SELECT count(*) FROM training_booking) < 65 * fragments
        OR (SELECT count(*) FROM visit) < 64 * fragments
        OR (SELECT count(*) FROM equipment) < 42 * fragments THEN
        RAISE EXCEPTION 'Не все локальные или консолидированные записи загружены';
    END IF;
    IF node_id <> 3 AND (EXISTS (SELECT FROM training WHERE id_club <> node_id)
         OR EXISTS (SELECT FROM equipment WHERE id_club <> node_id)
         OR EXISTS (SELECT FROM visit WHERE id_club <> node_id)) THEN
        RAISE EXCEPTION 'На узле клуба обнаружены чужие локальные записи';
    END IF;
    IF EXISTS (SELECT FROM membership AS m WHERE NOT EXISTS (SELECT FROM client AS c WHERE c.id_client = m.id_client))
        OR EXISTS (SELECT FROM training_booking AS b WHERE NOT EXISTS (
            SELECT FROM training AS t WHERE t.id_training = b.id_training)
            OR NOT EXISTS (SELECT FROM client AS c WHERE c.id_client = b.id_client))
        OR EXISTS (SELECT FROM visit AS v WHERE NOT EXISTS (
            SELECT FROM membership AS m WHERE m.id_membership = v.id_membership)) THEN
        RAISE EXCEPTION 'Нарушена ссылочная целостность после обмена';
    END IF;
    IF EXISTS (
        SELECT FROM training AS t LEFT JOIN training_booking AS b USING (id_training)
        GROUP BY t.id_training, t.free, t.max_participants
        HAVING t.free <> t.max_participants - count(*) FILTER (WHERE b.status = 'confirmed')
            OR (t.free > 0 AND count(*) FILTER (WHERE b.status = 'waiting') > 0)
    ) THEN
        RAISE EXCEPTION 'Несогласованное количество мест на тренировке';
    END IF;
END
$$;

SELECT * FROM (VALUES
    ('club',                (SELECT count(*) FROM club)),
    ('membership_type',     (SELECT count(*) FROM membership_type)),
    ('trainer',             (SELECT count(*) FROM trainer)),
    ('trainer_certificate', (SELECT count(*) FROM trainer_certificate)),
    ('training_type',       (SELECT count(*) FROM training_type)),
    ('equipment_type',      (SELECT count(*) FROM equipment_type)),
    ('equipment_model',     (SELECT count(*) FROM equipment_model)),
    ('client',              (SELECT count(*) FROM client)),
    ('membership',          (SELECT count(*) FROM membership)),
    ('training',            (SELECT count(*) FROM training)),
    ('training_booking',    (SELECT count(*) FROM training_booking)),
    ('visit',                (SELECT count(*) FROM visit)),
    ('equipment',           (SELECT count(*) FROM equipment))
) AS counts(relation, rows);

SELECT s.subname AS subscription, s.subenabled AS enabled, stats.pid IS NOT NULL AS connected
FROM pg_subscription AS s LEFT JOIN pg_stat_subscription AS stats
    ON stats.subid = s.oid AND stats.relid IS NULL
ORDER BY s.subname;
