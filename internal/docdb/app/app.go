// Package app implements docdb use-case ports.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/docdb/domain/engine"
	"github.com/JLugagne/capsilo/internal/docdb/domain/repositories/schemarepo"
	"github.com/JLugagne/capsilo/internal/docdb/domain/usecases/docdbuc"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
)

// Deps configures the docdb App. Admin may be nil on the restricted frontend pod.
type Deps struct {
	Schemas             schemarepo.SchemaRepository
	Admin               engine.AdminEngine
	Docs                engine.DocumentEngine
	MasterKey           []byte
	DefaultMaxSizeBytes int64
	HardMaxSizeBytes    int64
	Now                 func() time.Time
}

// App implements all docdb use-case ports.
type App struct {
	schemas             schemarepo.SchemaRepository
	admin               engine.AdminEngine
	docs                engine.DocumentEngine
	masterKey           []byte
	defaultMaxSizeBytes int64
	hardMaxSizeBytes    int64
	now                 func() time.Time
}

var (
	_ docdbuc.SchemaCommands   = (*App)(nil)
	_ docdbuc.DocumentCommands = (*App)(nil)
	_ docdbuc.DocumentQueries  = (*App)(nil)
)

func New(d Deps) *App {
	now := d.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	defMax := d.DefaultMaxSizeBytes
	if defMax <= 0 {
		defMax = 10 << 20
	}
	hardMax := d.HardMaxSizeBytes
	if hardMax <= 0 {
		hardMax = 100 << 20
	}
	return &App{
		schemas:             d.Schemas,
		admin:               d.Admin,
		docs:                d.Docs,
		masterKey:           d.MasterKey,
		defaultMaxSizeBytes: defMax,
		hardMaxSizeBytes:    hardMax,
		now:                 now,
	}
}

const (
	docdbKeyPurpose = "capsilo-docdb-v1"
	encV2Prefix     = "v2:"
)

func (a *App) sealRolePassword(artefactID, rawPwd string) (string, error) {
	subkey, err := crypto.DeriveSubkey(a.masterKey, docdbKeyPurpose)
	if err != nil {
		return "", err
	}
	sealed, err := crypto.SealWithAAD(subkey, []byte(rawPwd), []byte(strings.ToLower(strings.TrimSpace(artefactID))))
	if err != nil {
		return "", err
	}
	return encV2Prefix + sealed, nil
}

func (a *App) openRolePassword(artefactID, encoded string) ([]byte, error) {
	if trimmed, ok := strings.CutPrefix(encoded, encV2Prefix); ok {
		subkey, err := crypto.DeriveSubkey(a.masterKey, docdbKeyPurpose)
		if err != nil {
			return nil, err
		}
		return crypto.OpenWithAAD(subkey, trimmed, []byte(strings.ToLower(strings.TrimSpace(artefactID))))
	}
	// Seamless fallback for pre-HKDF rows encrypted directly with masterKey.
	return crypto.Open(a.masterKey, encoded)
}

func (a *App) Provision(ctx context.Context, artefactID string, maxSizeBytes *int64) (*domain.SchemaInfo, error) {
	if a.admin == nil {
		return nil, domain.ErrAdminUnavailable
	}
	existing, err := a.schemas.FindByArtefactID(ctx, artefactID)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, domain.ErrSchemaNotFound) {
		return nil, err
	}

	quota := a.defaultMaxSizeBytes
	if maxSizeBytes != nil && *maxSizeBytes > 0 {
		quota = *maxSizeBytes
	}
	rawPwd, err := crypto.RandomToken(32)
	if err != nil {
		return nil, err
	}
	encPwd, err := a.sealRolePassword(artefactID, rawPwd)
	if err != nil {
		return nil, err
	}
	info, err := domain.NewSchemaInfo(artefactID, encPwd, quota, a.hardMaxSizeBytes, a.now())
	if err != nil {
		return nil, err
	}
	// Insert metadata row first to atomically elect one creator across concurrent pods.
	// A racing caller sees the unique conflict and returns the winning schema without
	// rotating the role password or dropping the live schema.
	if err := a.schemas.Create(ctx, info); err != nil {
		if existing, fErr := a.schemas.FindByArtefactID(ctx, artefactID); fErr == nil {
			return existing, nil
		}
		return nil, err
	}
	if err := a.admin.ProvisionSchema(ctx, info.SchemaName(), info.RoleName(), rawPwd, info.MaxSizeBytes()); err != nil {
		_ = a.schemas.Delete(ctx, artefactID)
		_ = a.admin.DropSchema(ctx, info.SchemaName(), info.RoleName())
		return nil, err
	}
	return info, nil
}

func (a *App) UpdateQuota(ctx context.Context, artefactID string, maxSizeBytes int64) (*domain.SchemaInfo, error) {
	if a.admin == nil {
		return nil, domain.ErrAdminUnavailable
	}
	info, err := a.schemas.FindByArtefactID(ctx, artefactID)
	if err != nil {
		return nil, err
	}
	if err := info.SetMaxSizeBytes(maxSizeBytes, a.hardMaxSizeBytes, a.now()); err != nil {
		return nil, err
	}
	if err := a.admin.UpdateQuota(ctx, info.SchemaName(), info.MaxSizeBytes()); err != nil {
		return nil, err
	}
	if err := a.schemas.UpdateQuota(ctx, info); err != nil {
		return nil, err
	}
	return info, nil
}

func (a *App) Drop(ctx context.Context, artefactID string) error {
	if a.admin == nil {
		return domain.ErrAdminUnavailable
	}
	info, err := a.schemas.FindByArtefactID(ctx, artefactID)
	if errors.Is(err, domain.ErrSchemaNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	a.docs.EvictPool(artefactID)
	if err := a.admin.DropSchema(ctx, info.SchemaName(), info.RoleName()); err != nil {
		return err
	}
	return a.schemas.Delete(ctx, artefactID)
}

func (a *App) SetRules(ctx context.Context, artefactID string, rules domain.Rules) (*domain.SchemaInfo, error) {
	if a.admin == nil {
		return nil, domain.ErrAdminUnavailable
	}
	info, err := a.schemas.FindByArtefactID(ctx, artefactID)
	if err != nil {
		return nil, err
	}
	if err := info.SetRules(rules, a.now()); err != nil {
		return nil, err
	}
	if err := a.schemas.UpdateRules(ctx, info); err != nil {
		return nil, err
	}
	return info, nil
}

func (a *App) GetSchemaInfo(ctx context.Context, artefactID string) (*domain.SchemaInfo, error) {
	return a.schemas.FindByArtefactID(ctx, artefactID)
}

func (a *App) credentials(ctx context.Context, artefactID string) (engine.Credentials, *domain.SchemaInfo, error) {
	info, err := a.schemas.FindByArtefactID(ctx, artefactID)
	if err != nil {
		return engine.Credentials{}, nil, err
	}
	pwdBytes, err := a.openRolePassword(info.ArtefactID(), info.EncryptedPassword())
	if err != nil {
		return engine.Credentials{}, nil, err
	}
	return engine.Credentials{
		ArtefactID: info.ArtefactID(),
		SchemaName: info.SchemaName(),
		RoleName:   info.RoleName(),
		Password:   string(pwdBytes),
	}, info, nil
}

func (a *App) UsedBytes(ctx context.Context, artefactIDs []string) (map[string]int64, error) {
	if len(artefactIDs) == 0 {
		return map[string]int64{}, nil
	}
	return a.schemas.UsedBytes(ctx, artefactIDs)
}

func (a *App) InstanceStats(ctx context.Context) (domain.InstanceStats, error) {
	usage, err := a.schemas.Usage(ctx)
	if err != nil {
		return domain.InstanceStats{}, err
	}
	return domain.NewInstanceStats(usage), nil
}

func (a *App) Stats(ctx context.Context, artefactID string) (domain.Stats, error) {
	creds, info, err := a.credentials(ctx, artefactID)
	if err != nil {
		return domain.Stats{}, err
	}
	st, err := a.docs.Stats(ctx, creds)
	if err != nil {
		return domain.Stats{}, err
	}
	st.ArtefactID = info.ArtefactID()
	st.SchemaName = info.SchemaName()
	st.MaxSizeBytes = info.MaxSizeBytes()
	return st, nil
}

func (a *App) ListDocuments(ctx context.Context, artefactID, collection string, opts engine.ListOptions, caller domain.Caller) ([]domain.Document, error) {
	if err := domain.ValidateCollection(collection); err != nil {
		return nil, err
	}
	if len(opts.Filter) > 0 {
		if err := domain.ValidateJSONObject(opts.Filter); err != nil {
			return nil, err
		}
	}
	if opts.Limit <= 0 || opts.Limit > 500 {
		opts.Limit = 100
	}
	if opts.Offset < 0 {
		opts.Offset = 0
	}
	creds, info, err := a.credentials(ctx, artefactID)
	if err != nil {
		return nil, err
	}
	return a.docs.List(ctx, creds, collection, opts, info.Rules().AccessFor(collection, caller))
}

func (a *App) QueryDocuments(ctx context.Context, artefactID, collection string, spec domain.QuerySpec, caller domain.Caller) (domain.QueryResult, error) {
	if err := domain.ValidateCollection(collection); err != nil {
		return domain.QueryResult{}, err
	}
	norm, err := domain.NormalizeQuery(spec)
	if err != nil {
		return domain.QueryResult{}, err
	}
	creds, info, err := a.credentials(ctx, artefactID)
	if err != nil {
		return domain.QueryResult{}, err
	}
	return a.docs.Query(ctx, creds, collection, norm, info.Rules().AccessFor(collection, caller))
}

func (a *App) GetDocument(ctx context.Context, artefactID, collection, id string, caller domain.Caller) (domain.Document, error) {
	if err := domain.ValidateCollection(collection); err != nil {
		return domain.Document{}, err
	}
	if err := domain.ValidateDocumentID(id); err != nil {
		return domain.Document{}, err
	}
	creds, info, err := a.credentials(ctx, artefactID)
	if err != nil {
		return domain.Document{}, err
	}
	return a.docs.Get(ctx, creds, collection, id, info.Rules().AccessFor(collection, caller))
}

func (a *App) PutDocument(ctx context.Context, artefactID, collection, id string, data json.RawMessage, expectedVersion *int, caller domain.Caller) (domain.Document, error) {
	if !caller.CanWrite {
		return domain.Document{}, domain.ErrReadOnly
	}
	if err := domain.ValidateCollection(collection); err != nil {
		return domain.Document{}, err
	}
	if err := domain.ValidateDocumentID(id); err != nil {
		return domain.Document{}, err
	}
	if err := domain.ValidateJSONObject(data); err != nil {
		return domain.Document{}, err
	}
	creds, info, err := a.credentials(ctx, artefactID)
	if err != nil {
		return domain.Document{}, err
	}
	// Fast pre-flight check before touching PostgreSQL.
	if int64(len(data)) > info.MaxSizeBytes() {
		return domain.Document{}, domain.ErrQuotaExceeded
	}
	return a.docs.Put(ctx, creds, collection, id, data, expectedVersion, info.Rules().AccessFor(collection, caller))
}

func (a *App) DeleteDocument(ctx context.Context, artefactID, collection, id string, caller domain.Caller) error {
	if !caller.CanWrite {
		return domain.ErrReadOnly
	}
	if err := domain.ValidateCollection(collection); err != nil {
		return err
	}
	if err := domain.ValidateDocumentID(id); err != nil {
		return err
	}
	creds, info, err := a.credentials(ctx, artefactID)
	if err != nil {
		return err
	}
	return a.docs.Delete(ctx, creds, collection, id, info.Rules().AccessFor(collection, caller))
}
