-- The API must NOT connect as superuser: superusers bypass row-level security.
CREATE ROLE grc LOGIN PASSWORD 'grc' NOSUPERUSER NOBYPASSRLS;
CREATE DATABASE grc OWNER grc;
