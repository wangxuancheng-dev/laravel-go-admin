package tenancy

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"

	"app/models"
)

// Drivers are the databases the app and its tenants may use: SQLite,
// Postgres, and MySQL or MariaDB.
var Drivers = []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver}

// Pool keeps one connection pool per tenant database. Each pool's idle
// connections close after a minute, and a pool nobody opened for evictAfter is
// closed, so a process that served many tenants doesn't hold a pool for each.
type Pool struct {
	maxConnections int

	mu        sync.Mutex
	conns     map[string]*pooled
	lastSweep time.Time
}

type pooled struct {
	conn     *db.DB
	lastUsed time.Time
}

// evictAfter outlives the longest job (RunTenantOperation's 30 minutes), so a
// pool still in use is never closed under its caller.
const evictAfter = time.Hour

func NewPool(maxConnections int) *Pool {
	return &Pool{maxConnections: maxConnections, conns: map[string]*pooled{}}
}

// OpenTenant opens the tenant's database URL and returns its pooled connection,
// with the application's encrypter when APP_KEY holds one, as the framework's
// own connections have it: tenant tables have encrypted columns too (a user's
// two-factor secret).
func (p *Pool) OpenTenant(ctx context.Context, tenant models.Tenant) (*db.DB, error) {
	dsn := tenant.DatabaseURL.Value
	if dsn == "" {
		return nil, fmt.Errorf("tenancy: tenant %q has no database url", tenant.Code)
	}
	conn, err := p.Open(dsn)
	if err != nil {
		return nil, err
	}
	if encrypter, err := crypt.From(ctx); err == nil {
		conn = conn.WithEncrypter(encrypter)
	}
	return conn, nil
}

func (p *Pool) Open(dsn string) (*db.DB, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now()
	p.sweep(now)
	if entry, ok := p.conns[dsn]; ok {
		entry.lastUsed = now
		return entry.conn, nil
	}

	conn, err := db.Open(db.Config{
		URL:            dsn,
		Name:           "tenant",
		MaxConnections: p.maxConnections,
		IdleTimeout:    time.Minute,
	}, Drivers...)
	if err != nil {
		return nil, err
	}
	p.conns[dsn] = &pooled{conn: conn, lastUsed: now}
	return conn, nil
}

// Len reports how many tenant pools are open.
func (p *Pool) Len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.conns)
}

// sweep closes pools unused for evictAfter, at most once a minute.
func (p *Pool) sweep(now time.Time) {
	if now.Sub(p.lastSweep) < time.Minute {
		return
	}
	p.lastSweep = now
	for dsn, entry := range p.conns {
		if now.Sub(entry.lastUsed) >= evictAfter {
			_ = entry.conn.Close()
			delete(p.conns, dsn)
		}
	}
}

// Close closes the pooled connection to dsn, if any.
func (p *Pool) Close(dsn string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	entry, ok := p.conns[dsn]
	if !ok {
		return nil
	}
	delete(p.conns, dsn)
	return entry.conn.Close()
}

func (p *Pool) CloseAll() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	var errs []error
	for dsn, entry := range p.conns {
		errs = append(errs, entry.conn.Close())
		delete(p.conns, dsn)
	}
	return errors.Join(errs...)
}

// MaskURL hides the password of a database URL for display.
func MaskURL(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		return "(invalid url)"
	}
	return u.Redacted()
}
