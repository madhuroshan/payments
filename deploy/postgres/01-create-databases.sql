-- Runs once, when postgres data volume is first created. 
-- One database per service, each service owns its own database and user.
CREATE DATABASE wallet;
CREATE DATABASE auth;
CREATE DATABASE transfer;