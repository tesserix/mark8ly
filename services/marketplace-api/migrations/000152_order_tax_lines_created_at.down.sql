-- Intentionally a no-op. Production had created_at before 000152 ran (added
-- outside the migrations), so dropping it here would break the running API,
-- and narrowing rate back to NUMERIC(5,2) would round stored fractions
-- (0.08875 -> 0.09). Rolling back past 152 leaves the widened table as is,
-- which the 151 code reads and writes fine.
SELECT 1;
