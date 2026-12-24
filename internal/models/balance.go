package models

import "github.com/jackc/pgx/v5/pgtype"

// Balance contains the available and lifetime withdrawn loyalty points.
type Balance struct {
	Current   pgtype.Numeric
	Withdrawn pgtype.Numeric
}
