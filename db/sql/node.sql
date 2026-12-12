BEGIN;

SELECT format('ALTER DATABASE fitness SET fitness.node_id TO %L', :'node_id') \gexec
ALTER DATABASE fitness SET timezone TO 'Europe/Moscow';
SET LOCAL fitness.node_id TO :'node_id';

CREATE ROLE fitness_exchange WITH LOGIN REPLICATION PASSWORD :'exchange_password';
GRANT USAGE ON SCHEMA public, lab TO fitness_exchange;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO fitness_exchange;
GRANT SELECT ON lab.client_change, lab.daily_marker TO fitness_exchange;
GRANT UPDATE (batch_token) ON lab.daily_marker TO fitness_exchange;

SELECT format('ALTER SEQUENCE lab.%1$I MINVALUE %2$s MAXVALUE %3$s START WITH %2$s RESTART WITH %2$s',
              sequence_name, first_id, first_id + 998999)
FROM unnest(ARRAY['client_id_seq', 'membership_id_seq', 'training_id_seq', 'booking_id_seq',
                  'visit_id_seq', 'equipment_id_seq']) AS sequence_name
CROSS JOIN (SELECT lab.node_id() * 1000000 + 1000 AS first_id) AS id_range
\gexec

CREATE PUBLICATION client_versions FOR TABLE lab.client_change WITH (publish = 'insert');
SELECT lab.node_id() IN (1, 2) AS is_club \gset
\if :is_club
    CREATE PUBLICATION memberships FOR TABLE membership WITH (publish = 'insert, update, delete');
    CREATE PUBLICATION training_rollup FOR TABLE training, training_booking WITH (publish = 'insert, update, delete');
    CREATE PUBLICATION daily_rollup FOR TABLE visit, equipment, lab.daily_marker WITH (publish = 'insert, update, delete');
\endif

INSERT INTO lab.seed_step VALUES ('node');
COMMIT;
