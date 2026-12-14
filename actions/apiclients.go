package actions

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"app/internal/apiscope"
	"app/internal/loginsec"
	"app/internal/softdelete"
	"app/models"
)

// IssueAPIClient creates a third-party client key; plain key returned once.
// Pass userID=nil for a tenant service account.
func IssueAPIClient(ctx context.Context, userID *int64, name, scopes, allowedIPs string) (plain string, client models.APIClient, err error) {
	scopes = apiscope.Normalize(scopes)
	plain = "ck_" + str.Random(40)
	client = models.APIClient{
		UserID:     userID,
		Name:       name,
		KeyHash:    HashToken(plain),
		Scopes:     scopes,
		AllowedIPs: NormalizeIPList(allowedIPs),
	}
	if err := model.Create(ctx, &client); err != nil {
		return "", models.APIClient{}, err
	}
	return plain, client, nil
}

// ErrAPIClientIPDenied means the key is right but ip isn't on the client's list.
var ErrAPIClientIPDenied = errors.New("api client: address not allowed")

// FindAPIClientActor resolves a client key used from ip. User may be nil for
// service accounts. A key used from an address its client doesn't allow
// returns the client with ErrAPIClientIPDenied, so the caller can record it.
func FindAPIClientActor(ctx context.Context, plain, ip string) (*models.APIClient, *models.User, error) {
	if plain == "" {
		return nil, nil, nil
	}
	client, err := model.Query[models.APIClient]().Where("key_hash", "=", HashToken(plain)).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	if list := client.IPList(); len(list) > 0 && !loginsec.Covers(list, ip) {
		return &client, nil, ErrAPIClientIPDenied
	}
	now := date.Now(ctx)
	_ = model.Update(ctx, &client, db.Values{"last_used_at": now})

	if client.UserID == nil {
		return &client, nil, nil
	}
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(ctx, *client.UserID)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	return &client, &user, nil
}

func ListAPIClients(ctx context.Context) ([]models.APIClient, error) {
	return model.Query[models.APIClient]().OrderByDesc("id").Get(ctx)
}

// UpdateAPIClientIPs replaces the addresses client may be used from.
func UpdateAPIClientIPs(ctx context.Context, client *models.APIClient, allowedIPs string) error {
	return model.Update(ctx, client, db.Values{"allowed_ips": NormalizeIPList(allowedIPs)})
}

// NormalizeIPList trims, drops blanks and repeats, and joins with commas.
func NormalizeIPList(raw string) string {
	var out []string
	for _, entry := range (models.APIClient{AllowedIPs: raw}).IPList() {
		if !slices.Contains(out, entry) {
			out = append(out, entry)
		}
	}
	return strings.Join(out, ",")
}

// APIClientDenial is the latest address a client's key was refused from.
type APIClientDenial struct {
	IP string    `json:"ip"`
	At time.Time `json:"at"`
}

// LastAPIClientDenials maps client id to its latest refused address within
// the past week, read from the security log.
func LastAPIClientDenials(ctx context.Context) (map[int64]APIClientDenial, error) {
	rows, err := model.Query[models.SecurityLog]().
		Where("event", "=", models.SecAPIClientIPDenied).
		Where("created_at", ">=", date.Now(ctx).AddDate(0, 0, -7)).
		OrderByDesc("id").
		Limit(500).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := map[int64]APIClientDenial{}
	for _, row := range rows {
		if row.Meta == nil || row.IP == nil {
			continue
		}
		var meta struct {
			ClientID int64 `json:"client_id"`
		}
		if json.Unmarshal([]byte(*row.Meta), &meta) != nil || meta.ClientID == 0 {
			continue
		}
		if _, seen := out[meta.ClientID]; !seen {
			out[meta.ClientID] = APIClientDenial{IP: *row.IP, At: row.CreatedAt}
		}
	}
	return out, nil
}

func RevokeAPIClient(ctx context.Context, id int64) error {
	client, err := model.Query[models.APIClient]().Find(ctx, id)
	if err != nil {
		return err
	}
	return model.Delete(ctx, &client)
}

// RotateAPIClientKey replaces the client key hash and returns the new plain key once.
func RotateAPIClientKey(ctx context.Context, id int64) (plain string, client models.APIClient, err error) {
	client, err = model.Query[models.APIClient]().Find(ctx, id)
	if err != nil {
		return "", models.APIClient{}, err
	}
	plain = "ck_" + str.Random(40)
	if err := model.Update(ctx, &client, db.Values{"key_hash": HashToken(plain)}); err != nil {
		return "", models.APIClient{}, err
	}
	client.KeyHash = HashToken(plain)
	return plain, client, nil
}
