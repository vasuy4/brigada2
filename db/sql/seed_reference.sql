BEGIN;

INSERT INTO club (id_club, address, max_capacity, opening_time, closing_time, phone, email, created_at, updated_at)
SELECT n, 'Москва, ' || CASE n
           WHEN 1 THEN '1-я Учебная улица, 10'
           WHEN 2 THEN '2-я Учебная улица, 20'
           ELSE format('Проектируемый проезд, %s', n * 10) END,
       120 + n * 5, time '07:00', time '23:00', '+7000110' || lpad(n::text, 4, '0'),
       'club' || n || '@fitness.test', timestamptz '2024-01-15 10:00+03', timestamptz '2024-01-15 10:00+03'
FROM generate_series(1, 30) AS n;

INSERT INTO membership_type (id_membership_type, name, duration_days, price, allows_other_clubs, description)
SELECT n + tier * 15, format('%s %s дней', CASE tier WHEN 0 THEN 'Basic' ELSE 'Premium' END, days),
       days, round(790 + days * 38 * (1 + tier * 0.45), 2), tier = 1,
       CASE tier WHEN 0 THEN 'Посещение клуба покупки' ELSE 'Посещение всех клубов сети' END
FROM unnest(ARRAY[7, 14, 21, 30, 60, 90, 120, 150, 180, 210, 240, 270, 300, 330, 365])
    WITH ORDINALITY AS duration(days, n)
CROSS JOIN generate_series(0, 1) AS tier;

INSERT INTO trainer (id_trainer, full_name, work_format, birth_date, phone, email, hired_at, gender, career_start_date)
SELECT n,
       (ARRAY['Громов Артём', 'Волкова Алёна', 'Лебедев Илья', 'Романова Анна', 'Орлов Денис', 'Зайцева Ольга',
              'Морозов Павел', 'Соколова Елена'])[1 + (n - 1) % 8] || ' ' ||
       (CASE WHEN n % 2 = 1 THEN (ARRAY['Игоревич', 'Олегович', 'Андреевич', 'Сергеевич'])
                             ELSE (ARRAY['Игоревна', 'Олеговна', 'Андреевна', 'Сергеевна']) END)[1 + (n - 1) / 8],
       CASE WHEN n % 3 = 0 THEN 'part_time' ELSE 'full_time' END,
       date '1985-03-01' + n * 97, '+7000220' || lpad(n::text, 4, '0'), 'trainer' || n || '@fitness.test',
       date '2021-02-01' + n * 18, CASE WHEN n % 2 = 1 THEN 'м' ELSE 'ж' END,
       date '2010-05-10' + n * 72
FROM generate_series(1, 32) AS n;

INSERT INTO trainer_certificate (id_certificate, id_trainer, title, issued_at, document_number)
SELECT n, 1 + (n - 1) % 32,
       CASE WHEN n <= 32 THEN 'Инструктор групповых программ' ELSE 'Первая помощь в спортивном зале' END,
       date '2022-01-15' + n * 21, 'FIT-CERT-' || lpad(n::text, 4, '0')
FROM generate_series(1, 48) AS n;

INSERT INTO training_type (id_training_type, name, duration, description)
SELECT n, name, (ARRAY[30, 45, 50, 60, 75])[1 + (n - 1) % 5], 'Групповая тренировка по расписанию клуба'
FROM unnest(ARRAY[
    'Функциональная тренировка', 'Пилатес', 'Сайкл', 'Йога для начинающих', 'Силовая йога', 'Стретчинг',
    'Табата', 'Круговая тренировка', 'Здоровая спина', 'Мобилити', 'Степ-аэробика', 'Кардиобокс',
    'Боди-баланс', 'Силовой класс', 'Гиревой класс', 'Тренировка с петлями', 'Беговая техника',
    'Гребной класс', 'Мягкий фитнес', 'Дыхательная гимнастика', 'Суставная гимнастика', 'Барре',
    'Танцевальная аэробика', 'Латина-фитнес', 'Хип-хоп фитнес', 'Фитбол', 'Кор-тренировка',
    'Интервальная ходьба', 'Восстановление после нагрузки', 'Основы бокса'
]) WITH ORDINALITY AS t(name, n);

INSERT INTO equipment_type (id_equipment_type, name)
SELECT n, name FROM unnest(ARRAY[
    'Беговая дорожка', 'Велотренажёр', 'Спин-байк', 'Эллиптический тренажёр', 'Гребной тренажёр', 'Степпер',
    'Скамья', 'Силовая рама', 'Тренажёр Смита', 'Кроссовер', 'Тренажёр для жима ногами', 'Гравитрон',
    'Тренажёр для тяги сверху', 'Тренажёр для горизонтальной тяги', 'Тренажёр для разгибания ног',
    'Тренажёр для сгибания ног', 'Гиперэкстензия', 'Гантели', 'Гири', 'Гриф', 'Диски', 'Фитбол',
    'Степ-платформа', 'Медбол', 'Эспандер', 'Петли для тренировок', 'Плиометрическая тумба',
    'Боксёрская груша', 'Массажный ролл', 'Балансировочная платформа'
]) WITH ORDINALITY AS t(name, n);

INSERT INTO equipment_model (id_model, id_equipment_type, model_name)
SELECT t.id_equipment_type + (series - 1) * 30, t.id_equipment_type,
       format('FitLine %s-%s', t.id_equipment_type, CASE series WHEN 1 THEN 'S' ELSE 'Pro' END)
FROM equipment_type AS t CROSS JOIN generate_series(1, 2) AS series;

INSERT INTO lab.seed_step VALUES ('reference');
COMMIT;
