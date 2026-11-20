-- 0007_api_keys down: drop the API key records.
--
-- api_keys is not a ledger table, so dropping it does not touch the
-- append-only ledger rows. Dropping the table removes its grants with it.

DROP TABLE api_keys;
