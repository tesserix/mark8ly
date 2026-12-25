SET lock_timeout = '5s';
-- F199: the seller picks which Easyship item type a category declares.
-- NULL means "not chosen"; Easyship quotes then use the store default.
ALTER TABLE categories ADD COLUMN IF NOT EXISTS easyship_category varchar(40);
