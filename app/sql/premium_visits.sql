SELECT v.id_visit, v.check_in_at, v.check_out_at, c.address,
       v.id_club <> m.id_purchase_club
FROM office_data.visit AS v
JOIN public.membership AS m USING (id_membership)
JOIN public.membership_type AS mt USING (id_membership_type)
JOIN public.club AS c ON c.id_club = v.id_club
WHERE m.id_client = $1 AND mt.allows_other_clubs
ORDER BY v.check_in_at DESC, v.id_visit;
