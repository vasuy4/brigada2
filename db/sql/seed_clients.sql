BEGIN;

INSERT INTO client (id_client, full_name, phone, email, birth_date, gender, registered_at)
SELECT lab.node_id() * 1000000 + n,
       (ARRAY['Белов Кирилл', 'Макарова Мария', 'Новиков Иван', 'Крылова Дарья', 'Зуев Николай',
              'Фёдорова Ева', 'Никитин Максим', 'Смирнова Ирина', 'Котов Роман', 'Васильева Юлия'])[1 + (n - 1) % 10]
           || ' ' || (CASE WHEN n % 2 = 1 THEN (ARRAY['Ильич','Иванович','Александрович','Дмитриевич','Михайлович'])
                           ELSE (ARRAY['Сергеевна','Олеговна','Андреевна','Александровна','Дмитриевна']) END)
                         [1 + ((n - 1) / 10 + lab.node_id() - 1) % 5],
       CASE WHEN n = 2 THEN '+70009900002' ELSE '+70003' || lab.node_id() || lpad(n::text, 5, '0') END,
       CASE WHEN n = 2 THEN 'shared.contact@fitness.test' ELSE format('client%s-%s@fitness.test', lab.node_id(), n) END,
       date '1978-05-01' + lab.node_id() * 157 + n * 171,
       CASE WHEN n % 2 = 1 THEN 'м' ELSE 'ж' END,
       timestamptz '2026-06-01 09:00+03' + n * interval '1 day'
FROM generate_series(1, 45) AS n;

INSERT INTO lab.seed_step VALUES ('clients');
COMMIT;
