-- DEV ONLY — removes everything created by V001..V004 and the seed.
-- Afterwards re-run the migrations from V001.
DROP SCHEMA IF EXISTS user_qr CASCADE;
DROP ROLE IF EXISTS tmc_user_qr_app;
DROP ROLE IF EXISTS tmc_module_reader;
DROP ROLE IF EXISTS tmc_edge_sync;
DROP ROLE IF EXISTS tmc_audit_reader;
