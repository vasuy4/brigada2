\pset pager off

SELECT id_client, email, updated_at, last_writer_node_id
FROM public.client
WHERE id_client IN (1000001, 1000002) AND deleted_at IS NULL
ORDER BY id_client;

SELECT id_training, starts_at, free, max_participants
FROM public.training WHERE id_training = :'training_id'::integer;

SELECT id_booking, id_training, id_client, status
FROM public.training_booking WHERE id_training = :'training_id'::integer
ORDER BY id_booking;

SELECT lab.node_id() = 3 AS is_office \gset
\if :is_office
    SELECT s.subname, s.subpublications, s.subenabled,
           EXISTS (
               SELECT FROM pg_stat_subscription
               WHERE subid = s.oid AND relid IS NULL AND pid IS NOT NULL
           ) AS connected
    FROM pg_subscription AS s
    WHERE s.subname = 'sub_office_club1';
\endif
