package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

const tripViewSelect = `
	SELECT t.external_id, t.line_code,
	       t.origin, o.city, o.timezone,
	       t.destination, d.city, d.timezone,
	       t.departure_at, t.arrival_at, t.status,
	       dr.registration, dr.name, v.prefix
	FROM trips t
	JOIN terminals o ON o.code = t.origin
	JOIN terminals d ON d.code = t.destination
	LEFT JOIN drivers dr ON dr.id = t.driver_id
	LEFT JOIN vehicles v ON v.id = t.vehicle_id`

func (t Tx) LoadTripView(ctx context.Context, tripID int64) (domain.TripView, error) {
	view, err := scanTripView(t.tx.QueryRow(ctx, tripViewSelect+` WHERE t.id = $1`, tripID), locations{})
	if err != nil {
		return domain.TripView{}, fmt.Errorf("load trip %d: %w", tripID, err)
	}
	return view, nil
}

type locations map[string]*time.Location

func (l locations) load(name string) (*time.Location, error) {
	if location, cached := l[name]; cached {
		return location, nil
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("load timezone %q: %w", name, err)
	}
	l[name] = location
	return location, nil
}

func scanTripView(row pgx.Row, cache locations) (domain.TripView, error) {
	var (
		view                        domain.TripView
		status                      string
		originZone, destinationZone string
		registration, name, prefix  *string
	)
	err := row.Scan(
		&view.ExternalID, &view.LineCode,
		&view.Origin.Code, &view.Origin.City, &originZone,
		&view.Destination.Code, &view.Destination.City, &destinationZone,
		&view.Departure, &view.Arrival, &status,
		&registration, &name, &prefix,
	)
	if err != nil {
		return domain.TripView{}, err
	}
	if view.Origin.Location, err = cache.load(originZone); err != nil {
		return domain.TripView{}, err
	}
	if view.Destination.Location, err = cache.load(destinationZone); err != nil {
		return domain.TripView{}, err
	}
	view.Status = domain.Status(status)
	if registration != nil {
		view.Allocation = &domain.AllocationView{DriverRegistration: *registration, DriverName: *name, VehiclePrefix: *prefix}
	}
	return view, nil
}
