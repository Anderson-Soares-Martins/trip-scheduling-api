-- +goose Up
INSERT INTO terminals (code, city, timezone) VALUES
  ('BSB', 'Brasília',    'America/Sao_Paulo'),
  ('GYN', 'Goiânia',     'America/Sao_Paulo'),
  ('FOR', 'Fortaleza',   'America/Fortaleza'),
  ('CBA', 'Cuiabá',      'America/Cuiaba'),
  ('PVH', 'Porto Velho', 'America/Porto_Velho'),
  ('MAO', 'Manaus',      'America/Manaus');

INSERT INTO garages (code, name) VALUES
  ('GAR01', 'Garagem Cuiabá'),
  ('GAR02', 'Garagem Brasília');

INSERT INTO drivers (registration, name, garage_id)
SELECT d.registration, d.name, g.id
FROM (VALUES
  ('12345', 'João Silva',     'GAR01'),
  ('23456', 'Maria Souza',    'GAR01'),
  ('34567', 'Pedro Almeida',  'GAR01'),
  ('45678', 'Ana Oliveira',   'GAR02'),
  ('56789', 'Carlos Pereira', 'GAR02')
) AS d (registration, name, garage_code)
JOIN garages g ON g.code = d.garage_code;

INSERT INTO vehicles (prefix, garage_id)
SELECT v.prefix, g.id
FROM (VALUES
  ('40512', 'GAR01'),
  ('40513', 'GAR01'),
  ('40514', 'GAR01'),
  ('50101', 'GAR02'),
  ('50102', 'GAR02')
) AS v (prefix, garage_code)
JOIN garages g ON g.code = v.garage_code;

INSERT INTO trips (
  external_id, garage_id, line_code, origin, destination,
  departure_at, arrival_at, departure_local, arrival_local,
  status, source_updated_at, cancelled_at
)
SELECT
  t.external_id, g.id, t.line_code, t.origin, t.destination,
  t.departure_local AT TIME ZONE o.timezone,
  t.arrival_local AT TIME ZONE d.timezone,
  t.departure_local, t.arrival_local,
  t.status, timestamptz '2026-11-30T14:05:00Z',
  CASE WHEN t.status = 'cancelled' THEN timestamptz '2026-11-30T14:05:00Z' END
FROM (VALUES
  ('V20261201001', 'GAR01', 'L1020', 'CBA', 'GYN', timestamp '2026-12-01 20:00', timestamp '2026-12-02 11:00', 'scheduled'),
  ('V20261201002', 'GAR01', 'L1021', 'GYN', 'CBA', timestamp '2026-12-01 08:00', timestamp '2026-12-01 21:00', 'scheduled'),
  ('V20261201003', 'GAR01', 'L2030', 'BSB', 'GYN', timestamp '2026-12-01 06:00', timestamp '2026-12-01 09:30', 'scheduled'),
  ('V20261201004', 'GAR01', 'L3040', 'CBA', 'PVH', timestamp '2026-12-01 23:30', timestamp '2026-12-02 21:30', 'scheduled'),
  ('V20261201005', 'GAR01', 'L1020', 'CBA', 'GYN', timestamp '2026-12-01 10:00', timestamp '2026-12-02 01:00', 'cancelled'),
  ('V20261201101', 'GAR02', 'L5050', 'BSB', 'FOR', timestamp '2026-12-01 07:00', timestamp '2026-12-02 09:00', 'scheduled'),
  ('V20261201102', 'GAR02', 'L6060', 'MAO', 'PVH', timestamp '2026-12-01 12:00', timestamp '2026-12-02 06:00', 'scheduled')
) AS t (external_id, garage_code, line_code, origin, destination, departure_local, arrival_local, status)
JOIN garages g ON g.code = t.garage_code
JOIN terminals o ON o.code = t.origin
JOIN terminals d ON d.code = t.destination;
