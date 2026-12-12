\pset pager off
\echo 'Участник 3 · узел ЦО'

\echo '3.1 · Всего посещений и незакрытые посещения по клубам'
SELECT c.id_club, c.address,
       count(*) AS visit_count,
       count(*) - count(v.check_out_at) AS open_visit_count
FROM visit AS v
JOIN club AS c USING (id_club)
GROUP BY c.id_club, c.address
ORDER BY c.id_club;

\echo '3.2 · Пары клиентов с одинаковым электронным адресом'
SELECT c1.email,
       c1.id_client AS first_client_id, c1.full_name AS first_client_name,
       c2.id_client AS second_client_id, c2.full_name AS second_client_name
FROM client AS c1
JOIN client AS c2 ON c1.email = c2.email AND c1.id_client < c2.id_client
WHERE c1.deleted_at IS NULL AND c2.deleted_at IS NULL AND c1.email <> ''
ORDER BY c1.email, c1.id_client, c2.id_client;

\echo '3.3 · Отменённые тренировки и число записей на них'
SELECT t.id_club, t.id_training, tt.name AS training_type, t.starts_at,
       count(b.id_booking) AS booking_count
FROM training AS t
JOIN training_type AS tt USING (id_training_type)
LEFT JOIN training_booking AS b USING (id_training)
WHERE t.status = 'cancelled'
GROUP BY t.id_club, t.id_training, tt.name, t.starts_at
ORDER BY t.id_club, t.starts_at, t.id_training;
