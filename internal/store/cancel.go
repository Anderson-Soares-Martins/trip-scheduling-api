package store

import (
	"context"
	"fmt"
	"time"
)

func (t Tx) CancelTrip(ctx context.Context, tripID int64, at time.Time) error {
	_, err := t.tx.Exec(ctx, `
		UPDATE trips SET
		  status = 'cancelled', cancelled_at = $2,
		  driver_id = NULL, vehicle_id = NULL, rest_until = NULL, allocated_at = NULL,
		  updated_at = now()
		WHERE id = $1`,
		tripID, at,
	)
	if err != nil {
		return fmt.Errorf("cancel trip %d: %w", tripID, err)
	}
	return nil
}
