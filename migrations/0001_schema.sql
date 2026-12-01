-- +goose Up
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE garages (
  id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code varchar(6) NOT NULL UNIQUE CHECK (code ~ '^[A-Z0-9]{1,6}$'),
  name text NOT NULL
);

CREATE TABLE terminals (
  code     varchar(3) PRIMARY KEY CHECK (code ~ '^[A-Z]{3}$'),
  city     text NOT NULL,
  timezone text NOT NULL
);

CREATE TABLE drivers (
  id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  registration varchar(8) NOT NULL UNIQUE CHECK (registration ~ '^[0-9]{1,8}$'),
  name         text NOT NULL,
  garage_id    bigint NOT NULL REFERENCES garages(id)
);

CREATE TABLE vehicles (
  id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  prefix    varchar(6) NOT NULL UNIQUE CHECK (prefix ~ '^[A-Z0-9]{1,6}$'),
  garage_id bigint NOT NULL REFERENCES garages(id)
);

CREATE TABLE trips (
  id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  external_id       varchar(12) NOT NULL UNIQUE,
  garage_id         bigint NOT NULL REFERENCES garages(id),
  line_code         varchar(6) NOT NULL,
  origin            varchar(3) NOT NULL REFERENCES terminals(code),
  destination       varchar(3) NOT NULL REFERENCES terminals(code),
  departure_at      timestamptz NOT NULL,
  arrival_at        timestamptz NOT NULL,
  departure_local   timestamp   NOT NULL,
  arrival_local     timestamp   NOT NULL,
  status            text NOT NULL CHECK (status IN ('scheduled', 'cancelled')),
  source_updated_at timestamptz NOT NULL,
  driver_id         bigint REFERENCES drivers(id),
  vehicle_id        bigint REFERENCES vehicles(id),
  rest_until        timestamptz,
  allocated_at      timestamptz,
  cancelled_at      timestamptz,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),

  CONSTRAINT trips_origin_ne_destination CHECK (origin <> destination),
  CONSTRAINT trips_arrival_after_departure CHECK (arrival_at > departure_at),
  CONSTRAINT trips_allocation_complete CHECK (
    (driver_id IS NULL AND vehicle_id IS NULL AND rest_until IS NULL)
    OR (driver_id IS NOT NULL AND vehicle_id IS NOT NULL AND rest_until IS NOT NULL)),
  CONSTRAINT trips_cancelled_not_allocated CHECK (status = 'scheduled' OR driver_id IS NULL),

  CONSTRAINT trips_driver_no_overlap EXCLUDE USING gist (
    driver_id WITH =, tstzrange(departure_at, rest_until, '[)') WITH &&
  ) WHERE (driver_id IS NOT NULL),
  CONSTRAINT trips_vehicle_no_overlap EXCLUDE USING gist (
    vehicle_id WITH =, tstzrange(departure_at, arrival_at, '[)') WITH &&
  ) WHERE (vehicle_id IS NOT NULL)
);

CREATE INDEX trips_garage_departure_local ON trips (garage_id, departure_local);
