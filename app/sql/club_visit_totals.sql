SELECT c.id_club, c.address, count(*), count(*) - count(v.check_out_at)
FROM public.visit AS v
JOIN public.club AS c USING (id_club)
GROUP BY c.id_club, c.address
ORDER BY c.id_club;
