\pset pager off
\echo 'Участник 1 · расчётная дата 21.11.2026 · узел клуба 1'

\echo '1.1 · Расписание клуба 2 на неделю через postgres_fdw'
SELECT t.starts_at, tt.name AS training_type, tr.full_name AS trainer, t.free AS free_places
FROM peer_data.training AS t
JOIN training_type AS tt USING (id_training_type)
JOIN trainer AS tr USING (id_trainer)
WHERE t.id_club = 2 AND t.status = 'scheduled'
  AND t.starts_at >= timestamptz '2026-11-21 00:00+03'
  AND t.starts_at < timestamptz '2026-11-28 00:00+03'
ORDER BY t.starts_at, t.id_training;

\echo '1.2 · Действующие абонементы и доступные клубы клиента 1000004'
SELECT m.id_membership, mt.name AS plan, m.id_purchase_club, m.end_date,
       array_agg(c.id_club ORDER BY c.id_club) AS accessible_clubs
FROM membership AS m
JOIN membership_type AS mt USING (id_membership_type)
JOIN club AS c ON mt.allows_other_clubs OR c.id_club = m.id_purchase_club
WHERE m.id_client = 1000004 AND date '2026-11-21' BETWEEN m.start_date AND m.end_date
GROUP BY m.id_membership, mt.name, m.id_purchase_club, m.end_date
ORDER BY m.id_membership;

\echo '1.3 · История посещений клиента 1000001 Premium по данным ЦО'
SELECT v.id_visit, v.check_in_at, v.check_out_at, c.address,
       v.id_club <> m.id_purchase_club AS is_other_club
FROM office_data.visit AS v
JOIN membership AS m USING (id_membership)
JOIN membership_type AS mt USING (id_membership_type)
JOIN club AS c ON c.id_club = v.id_club
WHERE m.id_client = 1000001 AND mt.allows_other_clubs
ORDER BY v.check_in_at DESC, v.id_visit;
