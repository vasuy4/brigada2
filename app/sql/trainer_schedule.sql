SELECT t.id_training, tt.name, t.starts_at,
       t.starts_at + make_interval(mins => tt.duration), t.max_participants, t.free
FROM public.training AS t
JOIN public.training_type AS tt USING (id_training_type)
WHERE t.id_trainer = $1 AND t.id_club = 1 AND t.status = 'scheduled'
  AND t.starts_at >= ($2::date::timestamp AT TIME ZONE 'Europe/Moscow')
  AND t.starts_at < (($2::date + 7)::timestamp AT TIME ZONE 'Europe/Moscow')
ORDER BY t.starts_at, t.id_training;
