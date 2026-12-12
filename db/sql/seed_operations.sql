BEGIN;

INSERT INTO training (id_training, id_club, id_trainer, id_training_type, starts_at, max_participants, status)
SELECT lab.node_id() * 1000000 + n, lab.node_id(), (lab.node_id() - 1) * 16 + 1 + (n - 1) % 16,
       1 + (n - 1) % 30,
       CASE n WHEN 1 THEN timestamptz '2026-11-22 12:00+03'
              WHEN 2 THEN timestamptz '2026-11-23 16:00+03'
              ELSE timestamptz '2026-11-12 10:00+03' + (n % 24) * interval '1 day' + n * interval '10 minutes' END,
       CASE n WHEN 2 THEN 2 ELSE 8 + n % 10 END, 'scheduled'
FROM generate_series(1, 36) AS n;

INSERT INTO training_booking (id_booking, id_client, id_training, booking_time)
SELECT lab.node_id() * 1000000 + 1, 1000001, lab.node_id() * 1000000 + 1,
       timestamptz '2026-11-20 09:00+03';

INSERT INTO training_booking (id_booking, id_client, id_training, booking_time)
SELECT lab.node_id() * 1000000 + n, lab.node_id() * 1000000 + n + 3, lab.node_id() * 1000000 + 2,
       timestamptz '2026-11-20 10:00+03' + n * interval '1 minute'
FROM generate_series(2, 5) AS n ORDER BY n;

INSERT INTO training_booking (id_booking, id_client, id_training, booking_time)
SELECT lab.node_id() * 1000000 + n, lab.node_id() * 1000000 + 1 + n % 45,
       t.id_training, t.starts_at - interval '2 days'
FROM generate_series(6, 65) AS n
JOIN training AS t ON t.id_training = lab.node_id() * 1000000 + 3 + (n - 6) % 34;

UPDATE training_booking SET status = 'cancelled', cancelled_at = timestamptz '2026-11-21 08:00+03'
WHERE id_booking = lab.node_id() * 1000000 + 2;

UPDATE training SET status = 'completed' WHERE id_club = lab.node_id() AND starts_at < timestamptz '2026-11-21 00:00+03';
UPDATE training SET status = 'cancelled' WHERE id_training = lab.node_id() * 1000000 + 36;

INSERT INTO visit (id_visit, id_membership, id_club, check_in_at, check_out_at)
SELECT lab.node_id() * 1000000 + n, lab.node_id() * 1000000 + 1 + (n - 1) % 45, lab.node_id(),
       entered_at, CASE WHEN n % 14 <> 0 THEN entered_at + (45 + n % 55) * interval '1 minute' END
FROM generate_series(1, 63) AS n
CROSS JOIN LATERAL (
    SELECT timestamptz '2026-11-01 09:00+03' + n % 20 * interval '1 day' + n * interval '6 minutes' AS entered_at
) AS v;

INSERT INTO visit (id_visit, id_membership, id_club, check_in_at, check_out_at)
SELECT lab.node_id() * 1000000 + 64, (3 - lab.node_id()) * 1000000 + 1, lab.node_id(),
       timestamptz '2026-11-20 18:30+03', timestamptz '2026-11-20 20:00+03';

INSERT INTO equipment (id_equipment, id_club, id_model, status, inventory_number, purchased_at, last_service_at, description)
SELECT lab.node_id() * 1000000 + n, lab.node_id(), 1 + (n - 1 + (lab.node_id() - 1) * 18) % 60,
       CASE WHEN n % 17 = 0 THEN 'out_of_service' WHEN n % 9 = 0 THEN 'maintenance' ELSE 'operational' END,
       format('FC-%s-%s', lab.node_id(), lpad(n::text, 4, '0')), date '2024-02-01' + n * 8,
       CASE WHEN n % 13 <> 0 THEN date '2026-04-01' + n * 5 END, 'Инвентарь тренировочной зоны'
FROM generate_series(1, 42) AS n;

INSERT INTO lab.daily_marker VALUES (lab.node_id(), 'initial');
INSERT INTO lab.seed_step VALUES ('operations');
COMMIT;
