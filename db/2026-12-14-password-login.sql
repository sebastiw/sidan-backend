-- Password login support.

-- Replace the old plaintext/legacy reset-token columns with one hashed token + expiry.
-- password_classic_resetstring held plaintext tokens without expiry.
-- password_resetstring was never used by any code.
ALTER TABLE cl2007_members
    DROP COLUMN password_classic_resetstring,
    DROP COLUMN password_resetstring,
    ADD COLUMN password_reset_hash    VARCHAR(60) NULL COMMENT 'bcrypt hash of the reset token' AFTER password_classic,
    ADD COLUMN password_reset_expires DATETIME    NULL COMMENT 'reset token is invalid after this' AFTER password_reset_hash;

-- Time of the original login. Carried over on every refresh-token rotation so a
-- session can be capped at a maximum total lifetime. Existing rows get "now".
ALTER TABLE oauth2_sessions
    ADD COLUMN login_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP AFTER expires_at;
