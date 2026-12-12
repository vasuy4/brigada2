\pset pager off
\echo 'Участник 2 · расчётная дата 21.11.2026 · узел клуба 1'

\echo '2.1 · Ближайшие тренировки тренера 1 в клубе 1'
SELECT t.id_training, tt.name AS training_type, t.starts_at,
       t.starts_at + make_interval(mins => tt.duration) AS ends_at, t.max_participants, t.free
FROM training AS t
JOIN training_type AS tt USING (id_training_type)
WHERE t.id_trainer = 1
  AND t.id_club = 1
  AND t.status = 'scheduled'
  AND t.starts_at >= timestamptz '2026-11-21 00:00+03'
  AND t.starts_at < timestamptz '2026-11-28 00:00+03'
ORDER BY t.starts_at, t.id_training;

\echo '2.2 · Подтверждённые участники и лист ожидания тренировки 1000002'
SELECT b.id_booking, c.full_name, b.status, b.booking_time,
       CASE WHEN b.status = 'waiting' THEN
           row_number() OVER (PARTITION BY b.status ORDER BY b.booking_time, b.id_booking)
       END AS queue_position
FROM training_booking AS b
JOIN client AS c USING (id_client)
WHERE b.id_training = 1000002 AND b.status IN ('confirmed', 'waiting')
ORDER BY
    CASE b.status
        WHEN 'confirmed' THEN 0
        WHEN 'waiting' THEN 1
    END,
    b.booking_time,
    b.id_booking;

\echo '2.3 · Оборудование клуба 1 с просроченным обслуживанием (180 дней)'
SELECT e.inventory_number, et.name AS equipment_type, em.model_name, e.status,
       coalesce(e.last_service_at, e.purchased_at) AS last_service_or_purchase,
       date '2026-11-21' - coalesce(e.last_service_at, e.purchased_at) AS days_without_service
FROM equipment AS e
JOIN equipment_model AS em USING (id_model)
JOIN equipment_type AS et USING (id_equipment_type)
WHERE e.id_club = 1 AND coalesce(e.last_service_at, e.purchased_at) < date '2026-11-21' - 180
ORDER BY days_without_service DESC, e.inventory_number;
