package metrics

// Views are what every metric is measured on. Loading the sample data creates them, and the
// metric pages print them.
const completedOrders = `CREATE VIEW completed_orders AS
SELECT o.id, o.service, s.name AS seller, o.district,
  o.placed_at, o.day, -- the day in Singapore
  o.item_cents, o.voucher_cents, o.refund_cents, o.delivery_minutes
FROM orders o
LEFT JOIN sellers s ON s.id = o.seller_id
WHERE o.status = 'delivered'
  AND NOT o.is_test;`

const restaurantHours = `CREATE VIEW restaurant_hours AS
SELECT s.service, s.name AS seller, s.district, h.day, h.minutes
FROM hours_online h
JOIN sellers s ON s.id = h.seller_id;`

const shopStock = `CREATE VIEW shop_stock AS
SELECT s.service, s.name AS seller, s.district, c.day, c.product, c.out_of_stock
FROM stock_checks c
JOIN sellers s ON s.id = c.seller_id;`

// Views creates all of them in the current schema.
const Views = completedOrders + "\n" + restaurantHours + "\n" + shopStock
