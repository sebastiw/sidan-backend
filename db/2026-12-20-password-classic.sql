
-- drop old plaintext/legacy password column
ALTER TABLE cl2007_members
      DROP COLUMN password_classic;
