BEGIN;

CREATE SERVER :remote_a FOREIGN DATA WRAPPER postgres_fdw
    OPTIONS (host :'host_a', port :'port_a', dbname 'fitness', connect_timeout '5');
CREATE SERVER :remote_b FOREIGN DATA WRAPPER postgres_fdw
    OPTIONS (host :'host_b', port :'port_b', dbname 'fitness', connect_timeout '5');
CREATE USER MAPPING FOR postgres SERVER :remote_a OPTIONS (user 'fitness_exchange', password :'exchange_password');
CREATE USER MAPPING FOR postgres SERVER :remote_b OPTIONS (user 'fitness_exchange', password :'exchange_password');
CREATE SCHEMA :remote_a;
CREATE SCHEMA :remote_b;

SELECT lab.node_id() = 3 AS is_office \gset
\if :is_office
    IMPORT FOREIGN SCHEMA lab LIMIT TO (daily_marker) FROM SERVER :remote_a INTO :remote_a;
    IMPORT FOREIGN SCHEMA lab LIMIT TO (daily_marker) FROM SERVER :remote_b INTO :remote_b;
\else
    IMPORT FOREIGN SCHEMA public LIMIT TO (club, membership_type, trainer, trainer_certificate, training_type,
                                           equipment_type, equipment_model, visit)
        FROM SERVER :remote_a INTO :remote_a;
    IMPORT FOREIGN SCHEMA public LIMIT TO (training) FROM SERVER :remote_b INTO :remote_b;
\endif

INSERT INTO lab.seed_step VALUES ('foreign_servers');
COMMIT;
