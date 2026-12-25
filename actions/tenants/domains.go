package tenants

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/models"
)

// DomainTXTPrefix is the DNS subdomain where tenants place their verification
// TXT record (e.g. _verify.app.acme.com -> verification_token). Placing the
// token on the apex/host itself is also accepted.
const DomainTXTPrefix = "_verify."

var (
	dnsMu       sync.RWMutex
	lookupTXT   = net.DefaultResolver.LookupTXT
	lookupCNAME = net.DefaultResolver.LookupCNAME
)

// StubDNS replaces the DNS resolvers used by VerifyDomain for tests.
func StubDNS(
	txt func(context.Context, string) ([]string, error),
	cname func(context.Context, string) (string, error),
) func() {
	dnsMu.Lock()
	prevTXT, prevCNAME := lookupTXT, lookupCNAME
	if txt != nil {
		lookupTXT = txt
	}
	if cname != nil {
		lookupCNAME = cname
	}
	dnsMu.Unlock()
	return func() {
		dnsMu.Lock()
		lookupTXT, lookupCNAME = prevTXT, prevCNAME
		dnsMu.Unlock()
	}
}

// NewVerificationToken generates a random DNS verification token.
func NewVerificationToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("tenants: generate verification token: %v", err))
	}
	return "verify=" + hex.EncodeToString(b[:])
}

// AddDomain registers a pending custom domain for tenant with a fresh
// verification token.
func AddDomain(ctx context.Context, tenant models.Tenant, host string) (models.TenantDomain, error) {
	platform := tenancy.Platform(ctx)
	domain := models.TenantDomain{
		TenantID:          tenant.ID,
		Host:              strings.ToLower(strings.TrimSpace(host)),
		Status:            models.DomainPending,
		VerificationToken: NewVerificationToken(),
	}
	if err := model.Create(platform, &domain); err != nil {
		return models.TenantDomain{}, err
	}
	return domain, nil
}

// VerifyDomain checks DNS TXT and CNAME records for domain. When ownership is
// proven it marks the domain verified and clears cached host lookups.
func VerifyDomain(ctx context.Context, domain *models.TenantDomain, tenant models.Tenant) (bool, error) {
	if domain.IsVerified() {
		return true, nil
	}
	if !checkDomainDNS(ctx, domain.Host, domain.VerificationToken, tenant.Code) {
		return false, nil
	}
	now := date.Now(ctx).UTC()
	platform := tenancy.Platform(ctx)
	if err := model.Update(platform, domain, db.Values{
		"status":      models.DomainVerified,
		"verified_at": now,
	}); err != nil {
		return false, err
	}
	domain.Status = models.DomainVerified
	domain.VerifiedAt = &now
	if err := tenancy.ForgetHosts(ctx, domain.Host); err != nil {
		slog.WarnContext(ctx, "Tenant cache couldn't be cleared.", "host", domain.Host, "error", err)
	}
	return true, nil
}

// checkDomainDNS accepts either:
//  1. a TXT record on _verify.<host> or <host> matching token, or
//  2. a CNAME on <host> pointing to <tenantCode>.<baseDomain>.
func checkDomainDNS(ctx context.Context, host, token, tenantCode string) bool {
	dnsMu.RLock()
	txtFn, cnameFn := lookupTXT, lookupCNAME
	dnsMu.RUnlock()

	if token != "" {
		for _, target := range []string{DomainTXTPrefix + host, host} {
			records, err := txtFn(ctx, target)
			if err != nil {
				continue
			}
			for _, rec := range records {
				if strings.TrimSpace(rec) == token {
					return true
				}
			}
		}
	}

	if base := strings.ToLower(strings.TrimSpace(tenancy.ConfigFrom(ctx).BaseDomain)); base != "" && tenantCode != "" {
		expected := strings.ToLower(tenantCode) + "." + base
		cname, err := cnameFn(ctx, host)
		if err == nil {
			got := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(cname)), ".")
			if got == expected {
				return true
			}
		}
	}

	return false
}

// VerifyPendingDomains polls DNS for every pending custom domain on the
// platform database and activates those that pass.
func VerifyPendingDomains(ctx context.Context) (verified, pending int, err error) {
	platform := tenancy.Platform(ctx)
	domains, err := model.Query[models.TenantDomain]().
		Where("status", "=", models.DomainPending).
		OrderBy("id").
		Get(platform)
	if err != nil {
		return 0, 0, err
	}
	var errs []error
	for i := range domains {
		d := &domains[i]
		tenant, tErr := model.Query[models.Tenant]().Find(platform, d.TenantID)
		if tErr != nil {
			errs = append(errs, fmt.Errorf("domain %s: %w", d.Host, tErr))
			continue
		}
		ok, vErr := VerifyDomain(ctx, d, tenant)
		if vErr != nil {
			errs = append(errs, fmt.Errorf("domain %s: %w", d.Host, vErr))
			continue
		}
		if ok {
			verified++
		} else {
			pending++
		}
	}
	return verified, pending, errors.Join(errs...)
}

// SetPrimaryDomain marks one verified domain as the tenant's primary domain.
func SetPrimaryDomain(ctx context.Context, tenant models.Tenant, domainID int64) error {
	platform := tenancy.Platform(ctx)
	return db.Transaction(platform, func(tx context.Context) error {
		if _, err := model.Query[models.TenantDomain]().
			Where("tenant_id", "=", tenant.ID).
			Update(tx, db.Values{"is_primary": false}); err != nil {
			return err
		}
		_, err := model.Query[models.TenantDomain]().
			Where("tenant_id", "=", tenant.ID).
			Where("id", "=", domainID).
			Update(tx, db.Values{"is_primary": true})
		return err
	})
}

// SetDomainPurpose sets a verified domain aside for the console or visitors,
// or, with an empty purpose, opens it to both. The tenant's other hosts may
// serve more or less after it, so all their lookups are dropped.
func SetDomainPurpose(ctx context.Context, tenant models.Tenant, domain *models.TenantDomain, purpose string) error {
	if err := model.Update(tenancy.Platform(ctx), domain, db.Values{"purpose": purpose}); err != nil {
		return err
	}
	domain.Purpose = purpose
	forgetTenant(ctx, tenant)
	return nil
}

// DeleteDomain removes a custom domain and evicts the tenant's cached host lookups.
func DeleteDomain(ctx context.Context, tenant models.Tenant, domain *models.TenantDomain) error {
	platform := tenancy.Platform(ctx)
	host := domain.Host
	if err := model.Delete(platform, domain); err != nil {
		return err
	}
	if err := tenancy.ForgetHosts(ctx, host); err != nil {
		slog.WarnContext(ctx, "Tenant cache couldn't be cleared.", "host", host, "error", err)
	}
	// Its subdomain takes back what the domain was set aside for.
	forgetTenant(ctx, tenant)
	return nil
}
