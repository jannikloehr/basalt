-- Role layout (least privilege):
--   grc          schema owner; only used by "grc migrate"
--   grc_runtime  privilege group (row-level DML, append-only audit log)
--   grc_app      login of the running API, member of grc_runtime
-- None of them is superuser: superusers bypass row-level security.
CREATE ROLE grc LOGIN PASSWORD 'grc' NOSUPERUSER NOBYPASSRLS;
CREATE ROLE grc_runtime NOLOGIN;
CREATE ROLE grc_app LOGIN PASSWORD 'grc_app' NOSUPERUSER NOBYPASSRLS IN ROLE grc_runtime;
CREATE DATABASE grc OWNER grc;
