BEGIN;

INSERT INTO membership (id_membership, id_client, id_membership_type, id_purchase_club, start_date, end_date)
SELECT lab.node_id() * 1000000 + n, lab.node_id() * 1000000 + n, mt.id_membership_type, lab.node_id(),
       date '2026-10-10', date '2026-10-10' + mt.duration_days - 1
FROM generate_series(1, 45) AS n
JOIN membership_type AS mt ON mt.id_membership_type = 5 + n % 4 + CASE WHEN n % 2 = 1 THEN 15 ELSE 0 END;

INSERT INTO membership (id_membership, id_client, id_membership_type, id_purchase_club, start_date, end_date)
SELECT lab.node_id() * 1000000 + n, lab.node_id() * 1000000 + n - 45, 5, lab.node_id(),
       date '2026-07-01', date '2026-08-29'
FROM generate_series(46, 55) AS n;

INSERT INTO membership (id_membership, id_client, id_membership_type, id_purchase_club, start_date, end_date)
SELECT 2000056, 1000004, 6, 2, date '2026-10-15', date '2027-01-12'
WHERE lab.node_id() = 2;

INSERT INTO lab.seed_step VALUES ('memberships');
COMMIT;
