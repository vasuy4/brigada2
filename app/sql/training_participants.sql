SELECT b.id_booking, c.full_name, b.status, b.booking_time,
       CASE WHEN b.status = 'waiting' THEN
           row_number() OVER (PARTITION BY b.status ORDER BY b.booking_time, b.id_booking)
       END AS queue_position
FROM public.training_booking AS b
JOIN public.client AS c USING (id_client)
WHERE b.id_training = $1 AND b.status IN ('confirmed', 'waiting')
ORDER BY CASE WHEN b.status = 'confirmed' THEN 0 ELSE 1 END, b.booking_time, b.id_booking;
