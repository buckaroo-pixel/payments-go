// Package port — интерфейсы, которые нужны application-слою rank.
package port

import "context"

// DojoPointsReader — узкий порт вместо submissions целиком: rank зависит
// только от того, что реально использует.
type DojoPointsReader interface {
	DojoPoints(ctx context.Context, userID int64) (int, error)
}
