SELECT c1.email, c1.id_client, c1.full_name, c2.id_client, c2.full_name
FROM public.client AS c1
JOIN public.client AS c2 ON c1.email = c2.email AND c1.id_client < c2.id_client
WHERE c1.deleted_at IS NULL AND c2.deleted_at IS NULL AND c1.email <> ''
ORDER BY c1.email, c1.id_client, c2.id_client;
