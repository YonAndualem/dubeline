package ledger

import (
	"context"
	"sort"
	"sync"
	"time"
)

type memEntry struct {
	Entry
	shop, key string
	voided    bool
}

// Memory is a Store for tests and quick demos. It forgets everything on exit.
type Memory struct {
	mu      sync.Mutex
	entries []*memEntry
	names   map[[2]string]string
}

func NewMemory() *Memory { return &Memory{names: map[[2]string]string{}} }

func (m *Memory) balance(shop, key string) int64 {
	var sum int64
	for _, e := range m.entries {
		if e.shop != shop || e.key != key || e.voided {
			continue
		}
		if e.Kind == Credit {
			sum += e.Amount
		} else {
			sum -= e.Amount
		}
	}
	return sum
}

func (m *Memory) Save(_ context.Context, shop string, e Entry) (int64, error) {
	if err := check(e); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := Key(e.Customer)
	for _, old := range m.entries {
		if old.shop == shop && old.CallID == e.CallID && old.Turn == e.Turn {
			return m.balance(shop, old.key), nil
		}
	}
	if _, ok := m.names[[2]string{shop, key}]; !ok {
		m.names[[2]string{shop, key}] = e.Customer
	}
	e.ID, e.Created = int64(len(m.entries)+1), time.Now()
	m.entries = append(m.entries, &memEntry{Entry: e, shop: shop, key: key})
	return m.balance(shop, key), nil
}

func (m *Memory) Balance(_ context.Context, shop, customer string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.names[[2]string{shop, Key(customer)}]; !ok {
		return 0, ErrNotFound
	}
	return m.balance(shop, Key(customer)), nil
}

func (m *Memory) Balances(_ context.Context, shop string) ([]Balance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Balance
	for k, name := range m.names {
		if k[0] == shop {
			out = append(out, Balance{name, m.balance(shop, k[1])})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Amount != out[j].Amount {
			return out[i].Amount > out[j].Amount
		}
		return out[i].Customer < out[j].Customer
	})
	return out, nil
}

func (m *Memory) Recent(_ context.Context, shop string, limit int) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Entry
	for i := len(m.entries) - 1; i >= 0 && len(out) < limit; i-- {
		if e := m.entries[i]; e.shop == shop {
			row := e.Entry
			row.Customer, row.Voided = m.names[[2]string{shop, e.key}], e.voided
			out = append(out, row)
		}
	}
	return out, nil
}

func (m *Memory) LastInCall(_ context.Context, shop, callID string) (Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.entries) - 1; i >= 0; i-- {
		if e := m.entries[i]; e.shop == shop && e.CallID == callID && !e.voided {
			out := e.Entry
			out.Customer = m.names[[2]string{shop, e.key}]
			return out, nil
		}
	}
	return Entry{}, ErrNotFound
}

func (m *Memory) Void(_ context.Context, shop string, id int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.entries {
		if e.ID == id && e.shop == shop {
			e.voided = true
			return m.balance(shop, e.key), nil
		}
	}
	return 0, ErrNotFound
}
