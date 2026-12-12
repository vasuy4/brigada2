SELECT t.starts_at, tt.name, tr.full_name, t.free
FROM peer_data.training AS t
JOIN public.training_type AS tt USING (id_training_type)
JOIN public.trainer AS tr USING (id_trainer)
WHERE t.id_club = 2 AND t.status = 'scheduled'
  AND t.starts_at >= ($1::date::timestamp AT TIME ZONE 'Europe/Moscow')
  AND t.starts_at < (($1::date + 7)::timestamp AT TIME ZONE 'Europe/Moscow')
ORDER BY t.starts_at, t.id_training;
