package store

import (
	"context"
	"time"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/calendar"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BookingTx — транзакция создания Бронирования. Сервер читает Тип события и
// вставляет Бронирование в одной транзакции с уровнем READ COMMITTED.
type BookingTx interface {
	GetEventType(ctx context.Context, id string) (EventType, error)
	CreateBooking(ctx context.Context, arg CreateBookingParams) (CreateBookingRow, error)
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// Bookings — хранилище Бронирований поверх пула PostgreSQL.
type Bookings struct {
	pool *pgxpool.Pool
}

// NewBookings создаёт хранилище Бронирований.
func NewBookings(pool *pgxpool.Pool) *Bookings {
	return &Bookings{pool: pool}
}

// BeginBooking открывает транзакцию READ COMMITTED для создания Бронирования.
func (b *Bookings) BeginBooking(ctx context.Context) (BookingTx, error) {
	tx, err := b.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, err
	}
	return &bookingTx{tx: tx, queries: New(tx)}, nil
}

// GetBooking читает Бронирование вместе с вложенным Типом события.
func (b *Bookings) GetBooking(ctx context.Context, id pgtype.UUID) (GetBookingRow, error) {
	return New(b.pool).GetBooking(ctx, id)
}

// ListBookings возвращает предстоящие Бронирования, начиная строго после now,
// вместе с вложенным Типом события, по возрастанию startAt.
func (b *Bookings) ListBookings(ctx context.Context, now time.Time) ([]ListBookingsRow, error) {
	return New(b.pool).ListBookings(ctx, timestamptz(now))
}

// ListBookedIntervals возвращает Бронирования, пересекающиеся с диапазоном
// [from, to), в виде полуоткрытых интервалов.
func (b *Bookings) ListBookedIntervals(ctx context.Context, from, to time.Time) ([]calendar.Interval, error) {
	rows, err := New(b.pool).ListBookedIntervals(ctx, ListBookedIntervalsParams{
		RangeStart: timestamptz(from),
		RangeEnd:   timestamptz(to),
	})
	if err != nil {
		return nil, err
	}

	intervals := make([]calendar.Interval, 0, len(rows))
	for _, row := range rows {
		intervals = append(intervals, calendar.Interval{
			StartAt: row.StartAt.Time,
			EndAt:   row.EndAt.Time,
		})
	}
	return intervals, nil
}

type bookingTx struct {
	tx      pgx.Tx
	queries *Queries
}

func (b *bookingTx) GetEventType(ctx context.Context, id string) (EventType, error) {
	return b.queries.GetEventType(ctx, id)
}

func (b *bookingTx) CreateBooking(ctx context.Context, arg CreateBookingParams) (CreateBookingRow, error) {
	return b.queries.CreateBooking(ctx, arg)
}

func (b *bookingTx) Commit(ctx context.Context) error {
	return b.tx.Commit(ctx)
}

func (b *bookingTx) Rollback(ctx context.Context) error {
	return b.tx.Rollback(ctx)
}

// Timestamptz строит значение timestamptz из момента времени.
func timestamptz(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: true}
}
