SELECT m.id_membership, mt.name, m.id_purchase_club, m.end_date,
       string_agg(c.id_club::text, ', ' ORDER BY c.id_club)
FROM public.membership AS m
JOIN public.membership_type AS mt USING (id_membership_type)
JOIN public.club AS c ON mt.allows_other_clubs OR c.id_club = m.id_purchase_club
WHERE m.id_client = $1 AND $2::date BETWEEN m.start_date AND m.end_date
GROUP BY m.id_membership, mt.name, m.id_purchase_club, m.end_date
ORDER BY m.id_membership;
