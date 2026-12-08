-- Existing records keep their data; new tokens bind to this account revision.
ALTER TABLE users ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 1
    CHECK (auth_version BETWEEN 1 AND 9007199254740991);
