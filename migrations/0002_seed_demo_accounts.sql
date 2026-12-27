-- Demo accounts, matching the seed data of the original exercise (100.00,
-- 50.00 and 0.00 in minor units). Delete this file in a real deployment.
INSERT INTO accounts (id, name, balance) VALUES
    ('001', 'Mark', 10000),
    ('002', 'Jane',  5000),
    ('003', 'Adam',     0)
ON CONFLICT (id) DO NOTHING;
