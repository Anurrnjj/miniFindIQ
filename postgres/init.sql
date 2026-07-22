-- Runs once when the Postgres container first initializes.
-- Creates one database per service — the "database-per-service" isolation
-- pattern FindITQ uses. The 'findiq' role is created by POSTGRES_USER.
CREATE DATABASE auth_db;
CREATE DATABASE company_db;
CREATE DATABASE chatbot_db;
