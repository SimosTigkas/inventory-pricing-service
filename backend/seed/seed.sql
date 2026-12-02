-- Demo data: 21 bakery items with stock. Not a migration, so it never runs
-- on its own (and never touches the test database). Run it after the API
-- has started, because the API creates the tables:
--
--   docker compose exec -T db psql -U inventory -d inventory < backend/seed/seed.sql
--
-- Safe to run more than once: existing SKUs and stock rows are left alone.

BEGIN;

INSERT INTO items (sku, name, price_cents) VALUES
    ('COOKIE-1', 'Soft cookie XL',         260),
    ('PIE-1',    'Blueberry pie',          400),
    ('ROLL-1',   'Cinnamon roll',          350),
    ('CROIS-1',  'Butter croissant',       290),
    ('BAGUE-1',  'Sourdough baguette',     380),
    ('MUFF-1',   'Blueberry muffin',       320),
    ('CAKE-1',   'Carrot cake slice',      450),
    ('DONUT-1',  'Glazed donut',           240),
    ('BREAD-1',  'Rye bread loaf',         520),
    ('TART-1',   'Lemon tart',             420),
    ('BAGEL-1',  'Sesame bagel',           270),
    ('SCONE-1',  'Raisin scone',           300),
    ('ECLAIR-1', 'Chocolate eclair',       390),
    ('BUN-1',    'Cardamom bun',           330),
    ('PRETZ-1',  'Salted pretzel',         280),
    ('BROWN-1',  'Fudge brownie',          350),
    ('FOCAC-1',  'Rosemary focaccia',      480),
    ('MACAR-1',  'Pistachio macaron',      210),
    ('STRUD-1',  'Apple strudel slice',    430),
    ('CHEESE-1', 'Baked cheesecake slice', 490),
    ('DANISH-1', 'Raspberry danish',       340)
ON CONFLICT (sku) DO NOTHING;

INSERT INTO stock (item_id, on_hand)
SELECT items.id, seed.on_hand
FROM (VALUES
    ('COOKIE-1', 17),
    ('PIE-1',     5),
    ('ROLL-1',    4),
    ('CROIS-1',  24),
    ('BAGUE-1',  12),
    ('MUFF-1',   18),
    ('CAKE-1',    8),
    ('DONUT-1',  30),
    ('BREAD-1',  10),
    ('TART-1',    6),
    ('BAGEL-1',  20),
    ('SCONE-1',  14),
    ('ECLAIR-1',  9),
    ('BUN-1',    16),
    ('PRETZ-1',  15),
    ('BROWN-1',  12),
    ('FOCAC-1',   7),
    ('MACAR-1',  25),
    ('STRUD-1',   8),
    ('CHEESE-1',  6),
    ('DANISH-1', 11)
) AS seed (sku, on_hand)
JOIN items ON items.sku = seed.sku
ON CONFLICT (item_id) DO NOTHING;

COMMIT;
