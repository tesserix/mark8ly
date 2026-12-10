-- Reference values for currencies, aligned with seed/locations.json. The seed only inserts
-- missing rows, so databases seeded before these values changed (GKE prod, and AWS after the
-- cutover copy) kept "$" for AUD/CAD/SGD and 2 decimals for JPY/IDR. Idempotent.
UPDATE currencies SET symbol = 'A$' WHERE code = 'AUD' AND symbol <> 'A$';
UPDATE currencies SET symbol = 'C$' WHERE code = 'CAD' AND symbol <> 'C$';
UPDATE currencies SET symbol = 'S$' WHERE code = 'SGD' AND symbol <> 'S$';
UPDATE currencies SET decimal_places = 0 WHERE code IN ('JPY', 'IDR') AND decimal_places <> 0;
