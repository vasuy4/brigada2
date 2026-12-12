SELECT t.id_club, t.id_training, tt.name, t.starts_at, count(b.id_booking)
FROM public.training AS t
JOIN public.training_type AS tt USING (id_training_type)
LEFT JOIN public.training_booking AS b USING (id_training)
WHERE t.status = 'cancelled'
GROUP BY t.id_club, t.id_training, tt.name, t.starts_at
ORDER BY t.id_club, t.starts_at, t.id_training;
