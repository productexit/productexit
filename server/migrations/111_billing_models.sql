-- Products with no recurring billing: sold once (one_time), or free to use (none).
ALTER TABLE products DROP CONSTRAINT products_billing_model_check;
ALTER TABLE products ADD CONSTRAINT products_billing_model_check
    CHECK (billing_model IN ('subscription', 'usage_based', 'seat_based', 'one_time', 'none'));
