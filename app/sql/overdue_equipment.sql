SELECT e.inventory_number, et.name, em.model_name, e.status,
       coalesce(e.last_service_at, e.purchased_at),
       $1::date - coalesce(e.last_service_at, e.purchased_at) AS days_without_service
FROM public.equipment AS e
JOIN public.equipment_model AS em USING (id_model)
JOIN public.equipment_type AS et USING (id_equipment_type)
WHERE e.id_club = 1 AND $1::date - coalesce(e.last_service_at, e.purchased_at) > $2::integer
ORDER BY days_without_service DESC, e.inventory_number;
