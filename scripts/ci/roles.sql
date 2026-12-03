-- Roles and the central database of the role-refusal suite (tests/roles, F-001 §10, DV-5).
-- Run as a superuser by scripts/ci/roles.sh, which passes the passwords as psql variables:
--   psql -v app_password=… -v central_password=… -v migrator_password=… -v provisioner_password=… -f roles.sql
-- Idempotent: a rerun resets the passwords and recreates corevia_roles empty.
\set ON_ERROR_STOP on

select format('create role %I', name)
from unnest(array['app_central', 'central_migrator', 'tenant_migrator', 'tenant_provisioner']) as name
where not exists (select 1 from pg_roles where rolname = name)
\gexec

-- The application's runtime role: no CREATEDB, no CREATEROLE (ADR-0008 §3.3).
alter role app_central login nosuperuser nocreatedb nocreaterole password :'app_password';
-- Runs central migrations and owns the central database.
alter role central_migrator login nosuperuser nocreatedb nocreaterole password :'central_password';
-- Owns every tenant database and runs tenant migrations.
alter role tenant_migrator login nosuperuser nocreatedb nocreaterole password :'migrator_password';
-- Creates tenant roles and databases; not a superuser.
alter role tenant_provisioner login nosuperuser createdb createrole password :'provisioner_password';

-- DV-5: the provisioner may make the migrator a database owner and act as it for owner-only
-- steps, without inheriting its privileges; the migrator may terminate tenant sessions to drop.
grant tenant_migrator to tenant_provisioner with set true, inherit false;
grant pg_signal_backend to tenant_migrator;

drop database if exists corevia_roles with (force);
create database corevia_roles owner central_migrator;

revoke connect, temporary on database corevia_roles from public;
grant connect on database corevia_roles to app_central, central_migrator;

\connect corevia_roles
alter default privileges for role central_migrator in schema public
	grant select, insert, update, delete on tables to app_central;
alter default privileges for role central_migrator in schema public
	grant usage, select on sequences to app_central;
