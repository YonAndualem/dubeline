package ledger

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"

	_ "github.com/lib/pq"
)

//go:embed schema.sql
var schema string

type Postgres struct{ db *sql.DB }

// OpenPostgres connects and creates the tables if they are missing.
func OpenPostgres(ctx context.Context, url string) (*Postgres, error) {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return nil, err
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("set up database: %w", err)
	}
	return &Postgres{db}, nil
}

func (p *Postgres) Close() error { return p.db.Close() }

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func balanceOf(ctx context.Context, q querier, customerID int64) (sum int64, err error) {
	err = q.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(CASE kind WHEN 'credit' THEN amount_santim ELSE -amount_santim END), 0)
		FROM entries WHERE customer_id = $1 AND voided_at IS NULL`, customerID).Scan(&sum)
	return
}

func (p *Postgres) Save(ctx context.Context, shop string, e Entry) (int64, error) {
	if err := check(e); err != nil {
		return 0, err
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	// The no-op update returns the id for an existing customer and locks the row.
	var customerID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO customers (shop_phone, name, name_key) VALUES ($1, $2, $3)
		ON CONFLICT (shop_phone, name_key) DO UPDATE SET name_key = EXCLUDED.name_key
		RETURNING id`, shop, e.Customer, Key(e.Customer)).Scan(&customerID)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO entries (customer_id, kind, amount_santim, item, quantity, unit, call_id, turn)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (call_id, turn) DO NOTHING`,
		customerID, string(e.Kind), e.Amount, e.Item, e.Quantity, e.Unit, e.CallID, e.Turn)
	if err != nil {
		return 0, err
	}
	sum, err := balanceOf(ctx, tx, customerID)
	if err != nil {
		return 0, err
	}
	return sum, tx.Commit()
}

func (p *Postgres) Balance(ctx context.Context, shop, customer string) (int64, error) {
	var id int64
	err := p.db.QueryRowContext(ctx,
		`SELECT id FROM customers WHERE shop_phone = $1 AND name_key = $2`, shop, Key(customer)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return balanceOf(ctx, p.db, id)
}

func (p *Postgres) Balances(ctx context.Context, shop string) ([]Balance, error) {
	rows, err := p.db.QueryContext(ctx, `
		SELECT c.name, COALESCE(SUM(CASE e.kind WHEN 'credit' THEN e.amount_santim
		                                       WHEN 'payment' THEN -e.amount_santim END), 0) AS owed
		FROM customers c LEFT JOIN entries e ON e.customer_id = c.id AND e.voided_at IS NULL
		WHERE c.shop_phone = $1 GROUP BY c.id, c.name ORDER BY owed DESC, c.name`, shop)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Balance
	for rows.Next() {
		var b Balance
		if err := rows.Scan(&b.Customer, &b.Amount); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (p *Postgres) Recent(ctx context.Context, shop string, limit int) ([]Entry, error) {
	rows, err := p.db.QueryContext(ctx, `
		SELECT e.id, c.name, e.kind, e.amount_santim, e.item, e.quantity, e.unit, e.call_id, e.turn,
		       e.created_at, e.voided_at IS NOT NULL
		FROM entries e JOIN customers c ON c.id = e.customer_id
		WHERE c.shop_phone = $1 ORDER BY e.id DESC LIMIT $2`, shop, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.Customer, &e.Kind, &e.Amount, &e.Item, &e.Quantity, &e.Unit,
			&e.CallID, &e.Turn, &e.Created, &e.Voided); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (p *Postgres) LastInCall(ctx context.Context, shop, callID string) (Entry, error) {
	e := Entry{CallID: callID}
	err := p.db.QueryRowContext(ctx, `
		SELECT e.id, c.name, e.kind, e.amount_santim, e.item, e.quantity, e.unit, e.turn, e.created_at
		FROM entries e JOIN customers c ON c.id = e.customer_id
		WHERE c.shop_phone = $1 AND e.call_id = $2 AND e.voided_at IS NULL
		ORDER BY e.id DESC LIMIT 1`, shop, callID).
		Scan(&e.ID, &e.Customer, &e.Kind, &e.Amount, &e.Item, &e.Quantity, &e.Unit, &e.Turn, &e.Created)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

func (p *Postgres) Void(ctx context.Context, shop string, id int64) (int64, error) {
	var customerID int64
	err := p.db.QueryRowContext(ctx, `
		UPDATE entries e SET voided_at = COALESCE(e.voided_at, now()) FROM customers c
		WHERE e.id = $1 AND c.id = e.customer_id AND c.shop_phone = $2
		RETURNING e.customer_id`, id, shop).Scan(&customerID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return balanceOf(ctx, p.db, customerID)
}
