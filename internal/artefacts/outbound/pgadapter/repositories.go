package pgadapter

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// --- Folders ---

type folderRepository struct{ db DBTX }

func NewFolderRepository(db DBTX) folderrepo.FolderRepository { return &folderRepository{db: db} }

func scanFolder(row pgx.Row) (*domain.Folder, error) {
	var (
		id, ownerID, name string
		parentID          *string
		created, updated  time.Time
	)
	if err := row.Scan(&id, &ownerID, &parentID, &name, &created, &updated); err != nil {
		return nil, err
	}
	var pid *domain.FolderID
	if parentID != nil {
		v := domain.FolderID(*parentID)
		pid = &v
	}
	return domain.ReconstituteFolder(domain.FolderID(id), domain.UserID(ownerID), pid, name, created, updated), nil
}

func optFolderID(id *domain.FolderID) *string {
	if id == nil {
		return nil
	}
	s := string(*id)
	return &s
}

func (r *folderRepository) Create(ctx context.Context, f *domain.Folder) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_folders (id, owner_id, parent_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		string(f.ID()), string(f.OwnerID()), optFolderID(f.ParentID()), f.Name(), f.CreatedAt(), f.UpdatedAt(),
	)
	if err != nil {
		return wrap("create folder", err)
	}
	return nil
}

func (r *folderRepository) Update(ctx context.Context, f *domain.Folder) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE artefacts_folders SET parent_id = $1, name = $2, updated_at = $3
		WHERE id = $4 AND owner_id = $5`,
		optFolderID(f.ParentID()), f.Name(), f.UpdatedAt(), string(f.ID()), string(f.OwnerID()),
	)
	if err != nil {
		return wrap("update folder", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrFolderNotFound
	}
	return nil
}

func (r *folderRepository) Delete(ctx context.Context, id domain.FolderID, ownerID domain.UserID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM artefacts_folders WHERE id = $1 AND owner_id = $2`, string(id), string(ownerID))
	if err != nil {
		return wrap("delete folder", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrFolderNotFound
	}
	return nil
}

func (r *folderRepository) FindByIDForOwner(ctx context.Context, id domain.FolderID, ownerID domain.UserID) (*domain.Folder, error) {
	f, err := scanFolder(r.db.QueryRow(ctx, `
		SELECT id, owner_id, parent_id, name, created_at, updated_at
		FROM artefacts_folders WHERE id = $1 AND owner_id = $2`, string(id), string(ownerID)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrFolderNotFound
	}
	if err != nil {
		return nil, wrap("find folder", err)
	}
	return f, nil
}

func (r *folderRepository) ListByOwner(ctx context.Context, ownerID domain.UserID) ([]*domain.Folder, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, owner_id, parent_id, name, created_at, updated_at
		FROM artefacts_folders WHERE owner_id = $1 ORDER BY name ASC`, string(ownerID))
	if err != nil {
		return nil, wrap("list folders", err)
	}
	defer rows.Close()
	var out []*domain.Folder
	for rows.Next() {
		f, err := scanFolder(rows)
		if err != nil {
			return nil, wrap("scan folder", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// --- Artefacts & Versions ---

type artefactRepository struct{ db DBTX }

func NewArtefactRepository(db DBTX) artefactrepo.ArtefactRepository {
	return &artefactRepository{db: db}
}

const publicModeSQL = `COALESCE((SELECT p.public_access_mode FROM artefacts_instance_policy p WHERE p.id = 1), 'off')`

func effectivePublicSQL(now string) string {
	return `(CASE
		WHEN a.public_access = 'none' OR (a.public_access_expires_at IS NOT NULL AND a.public_access_expires_at <= ` + now + `) THEN 'none'
		WHEN ` + publicModeSQL + ` = 'off' THEN 'none'
		WHEN ` + publicModeSQL + ` = 'read_only' THEN 'read'
		ELSE a.public_access END)`
}

const artefactCols = `a.id, a.owner_id, a.folder_id, a.kind, a.title, a.description, a.entry_file, a.current_version, a.db_enabled, a.db_max_size_bytes, a.public_access, a.org_access, a.lock_version, a.created_at, a.updated_at, a.public_access_expires_at, a.deleted_at, a.allow_remix, a.forked_from, (a.public_password_hash IS NOT NULL), a.slug, ` + publicModeSQL + `, a.uploads_enabled, a.file_rules`

func scanArtefact(row pgx.Row) (*domain.Artefact, error) {
	var (
		id, ownerID, kind, title, desc, entry string
		folderID                              *string
		curVer, lockVer                       int
		dbEnabled                             bool
		dbMax                                 int64
		pubAccess, orgAccess, publicMode      string
		created, updated                      time.Time
		pubExpires, deletedAt                 *time.Time
		allowRemix, hasPassword               bool
		forkedFrom, slug                      *string
		uploadsEnabled                        bool
		fileRules                             domain.FileRules
	)
	if err := row.Scan(&id, &ownerID, &folderID, &kind, &title, &desc, &entry, &curVer, &dbEnabled, &dbMax, &pubAccess, &orgAccess, &lockVer, &created, &updated, &pubExpires, &deletedAt, &allowRemix, &forkedFrom, &hasPassword, &slug, &publicMode, &uploadsEnabled, &fileRules); err != nil {
		return nil, err
	}
	var fid *domain.FolderID
	if folderID != nil {
		v := domain.FolderID(*folderID)
		fid = &v
	}
	art := domain.ReconstituteArtefact(
		domain.ArtefactID(id), domain.UserID(ownerID), fid, title, desc, entry,
		curVer, dbEnabled, dbMax,
		domain.AccessLevel(pubAccess), domain.AccessLevel(orgAccess),
		lockVer, created, updated,
	)
	_ = art.SetKind(domain.ArtefactKind(kind))
	art.RestorePublicAccessExpiry(pubExpires)
	art.RestoreDeletedAt(deletedAt)
	art.RestoreRemix(allowRemix, optArtefactID(forkedFrom))
	art.RestorePublicPassword(hasPassword)
	art.RestorePublicAccessMode(domain.PublicAccessMode(publicMode))
	art.RestoreUploadsEnabled(uploadsEnabled)
	art.RestoreFileRules(fileRules)
	if slug != nil {
		art.RestoreSlug(*slug)
	}
	return art, nil
}

func optArtefactID(s *string) *domain.ArtefactID {
	if s == nil {
		return nil
	}
	id := domain.ArtefactID(*s)
	return &id
}

func artefactIDOrNil(id *domain.ArtefactID) *string {
	if id == nil {
		return nil
	}
	s := string(*id)
	return &s
}

func (r *artefactRepository) Create(ctx context.Context, a *domain.Artefact) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_artefacts (id, owner_id, folder_id, kind, title, description, entry_file, current_version, db_enabled, db_max_size_bytes, public_access, org_access, lock_version, created_at, updated_at, public_access_expires_at, allow_remix, forked_from, uploads_enabled, file_rules)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)`,
		string(a.ID()), string(a.OwnerID()), optFolderID(a.FolderID()), string(a.Kind()), a.Title(), a.Description(),
		a.EntryFile(), a.CurrentVersion(), a.DBEnabled(), a.DBMaxSizeBytes(),
		string(a.PublicAccess()), string(a.OrgAccess()),
		a.LockVersion(), a.CreatedAt(), a.UpdatedAt(), a.PublicAccessExpiresAt(),
		a.AllowRemix(), artefactIDOrNil(a.ForkedFrom()), a.UploadsEnabled(), a.FileRules(),
	)
	if err != nil {
		return wrap("create artefact", err)
	}
	return nil
}

func (r *artefactRepository) Update(ctx context.Context, a *domain.Artefact) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE artefacts_artefacts
		SET folder_id = $1, title = $2, description = $3, entry_file = $4,
		    current_version = $5, db_enabled = $6, db_max_size_bytes = $7,
		    public_access = $8, org_access = $9,
		    lock_version = lock_version + 1, updated_at = $10, public_access_expires_at = $13,
		    allow_remix = $14, uploads_enabled = $15, kind = $16
		WHERE id = $11 AND lock_version = $12`,
		optFolderID(a.FolderID()), a.Title(), a.Description(), a.EntryFile(),
		a.CurrentVersion(), a.DBEnabled(), a.DBMaxSizeBytes(),
		string(a.PublicAccess()), string(a.OrgAccess()), a.UpdatedAt(),
		string(a.ID()), a.LockVersion(), a.PublicAccessExpiresAt(), a.AllowRemix(),
		a.UploadsEnabled(), string(a.Kind()),
	)
	if err != nil {
		return wrap("update artefact", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrVersionConflict
	}
	return nil
}

func (r *artefactRepository) SetFileRules(ctx context.Context, id domain.ArtefactID, rules domain.FileRules) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE artefacts_artefacts SET file_rules = $2, lock_version = lock_version + 1
		WHERE id = $1 AND deleted_at IS NULL`, string(id), rules)
	if err != nil {
		return wrap("set file rules", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrArtefactNotFound
	}
	return nil
}

func (r *artefactRepository) Delete(ctx context.Context, id domain.ArtefactID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM artefacts_artefacts WHERE id = $1`, string(id))
	if err != nil {
		return wrap("delete artefact", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrArtefactNotFound
	}
	return nil
}

func (r *artefactRepository) FindByID(ctx context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
	a, err := scanArtefact(r.db.QueryRow(ctx, `SELECT `+artefactCols+` FROM artefacts_artefacts a WHERE a.id = $1 AND a.deleted_at IS NULL`, string(id)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrArtefactNotFound
	}
	if err != nil {
		return nil, wrap("find artefact", err)
	}
	return a, nil
}

func (r *artefactRepository) ListOwned(ctx context.Context, ownerID domain.UserID, folderID *domain.FolderID, rootOnly bool) ([]*domain.Artefact, error) {
	var (
		rows pgx.Rows
		err  error
	)
	switch {
	case folderID != nil:
		rows, err = r.db.Query(ctx, `SELECT `+artefactCols+` FROM artefacts_artefacts a WHERE a.owner_id = $1 AND a.folder_id = $2 AND a.deleted_at IS NULL ORDER BY a.updated_at DESC`, string(ownerID), string(*folderID))
	case rootOnly:
		rows, err = r.db.Query(ctx, `SELECT `+artefactCols+` FROM artefacts_artefacts a WHERE a.owner_id = $1 AND a.folder_id IS NULL AND a.deleted_at IS NULL ORDER BY a.updated_at DESC`, string(ownerID))
	default:
		rows, err = r.db.Query(ctx, `SELECT `+artefactCols+` FROM artefacts_artefacts a WHERE a.owner_id = $1 AND a.deleted_at IS NULL ORDER BY a.updated_at DESC`, string(ownerID))
	}
	if err != nil {
		return nil, wrap("list owned artefacts", err)
	}
	defer rows.Close()
	var out []*domain.Artefact
	for rows.Next() {
		a, err := scanArtefact(rows)
		if err != nil {
			return nil, wrap("scan owned artefact", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *artefactRepository) ListPublicOwned(ctx context.Context, ownerID domain.UserID) ([]*domain.Artefact, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+artefactCols+`
		FROM artefacts_artefacts a
		WHERE a.owner_id = $1
		  AND a.deleted_at IS NULL
		  AND (`+effectivePublicSQL("now()")+` <> 'none' OR a.org_access <> 'none')
		ORDER BY a.updated_at DESC`, string(ownerID))
	if err != nil {
		return nil, wrap("list public owned artefacts", err)
	}
	defer rows.Close()
	var out []*domain.Artefact
	for rows.Next() {
		a, err := scanArtefact(rows)
		if err != nil {
			return nil, wrap("scan public owned artefact", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *artefactRepository) ListSharedWith(ctx context.Context, userID domain.UserID, groups []string) ([]artefactrepo.SharedItem, error) {
	if groups == nil {
		groups = []string{}
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+artefactCols+`,
			MAX(CASE s.role
				WHEN 'owner' THEN 4
				WHEN 'editor' THEN 3
				WHEN 'contribute' THEN 2
				WHEN 'read' THEN 1
				ELSE 0
			END) AS max_rank
		FROM artefacts_artefacts a
		JOIN artefacts_shares s ON s.artefact_id = a.id
		WHERE a.owner_id <> $1
		  AND a.deleted_at IS NULL
		  AND (
			(s.principal_type = 'user' AND s.principal_id = $2)
			OR (s.principal_type = 'group' AND s.principal_id = ANY($3))
		  )
		GROUP BY a.id
		ORDER BY a.updated_at DESC`,
		string(userID), string(userID), groups)
	if err != nil {
		return nil, wrap("list shared artefacts", err)
	}
	defer rows.Close()
	var out []artefactrepo.SharedItem
	for rows.Next() {
		var maxRank int
		art, err := scanArtefact(rowWithExtras{Row: rows, extras: []any{&maxRank}})
		if err != nil {
			return nil, wrap("scan shared artefact", err)
		}
		effRole := domain.MaxRole(roleFromRank(maxRank), domain.MaxRole(art.OrgAccess().ToRole(), art.OpenPublicAccessAt(time.Now()).ToRole()))
		out = append(out, artefactrepo.SharedItem{Artefact: art, Role: effRole})
	}
	return out, rows.Err()
}

func (r *artefactRepository) SetPublicPassword(ctx context.Context, id domain.ArtefactID, hash string) error {
	var stored *string
	if hash != "" {
		stored = &hash
	}
	tag, err := r.db.Exec(ctx, `
		UPDATE artefacts_artefacts SET public_password_hash = $2
		WHERE id = $1 AND deleted_at IS NULL`, string(id), stored)
	if err != nil {
		return wrap("set public password", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrArtefactNotFound
	}
	return nil
}

func (r *artefactRepository) FindPublicPassword(ctx context.Context, id domain.ArtefactID) (string, error) {
	var hash *string
	err := r.db.QueryRow(ctx, `SELECT public_password_hash FROM artefacts_artefacts WHERE id = $1 AND deleted_at IS NULL`, string(id)).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrArtefactNotFound
	}
	if err != nil {
		return "", wrap("find public password", err)
	}
	if hash == nil {
		return "", nil
	}
	return *hash, nil
}

func (r *artefactRepository) SetSlug(ctx context.Context, id domain.ArtefactID, slug string) error {
	var stored *string
	if slug != "" {
		stored = &slug
	}
	tag, err := r.db.Exec(ctx, `
		UPDATE artefacts_artefacts SET slug = $2
		WHERE id = $1 AND deleted_at IS NULL`, string(id), stored)
	if err != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
			return domain.ErrSlugTaken
		}
		return wrap("set slug", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrArtefactNotFound
	}
	return nil
}

func (r *artefactRepository) FindBySlug(ctx context.Context, slug string) (*domain.Artefact, error) {
	a, err := scanArtefact(r.db.QueryRow(ctx, `SELECT `+artefactCols+` FROM artefacts_artefacts a WHERE a.slug = $1 AND a.deleted_at IS NULL`, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrArtefactNotFound
	}
	if err != nil {
		return nil, wrap("find artefact by slug", err)
	}
	return a, nil
}

func (r *artefactRepository) Trash(ctx context.Context, id domain.ArtefactID, at time.Time) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE artefacts_artefacts
		SET deleted_at = $2, public_access = 'none', public_access_expires_at = NULL, slug = NULL, lock_version = lock_version + 1
		WHERE id = $1 AND deleted_at IS NULL`, string(id), at)
	if err != nil {
		return wrap("trash artefact", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrArtefactNotFound
	}
	return nil
}

func (r *artefactRepository) Restore(ctx context.Context, id domain.ArtefactID, ownerID domain.UserID, notBefore, now time.Time) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE artefacts_artefacts
		SET deleted_at = NULL, updated_at = $4, lock_version = lock_version + 1
		WHERE id = $1 AND owner_id = $2 AND deleted_at IS NOT NULL AND deleted_at > $3`,
		string(id), string(ownerID), notBefore, now)
	if err != nil {
		return wrap("restore artefact", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrArtefactNotFound
	}
	return nil
}

func (r *artefactRepository) FindTrashed(ctx context.Context, id domain.ArtefactID, ownerID domain.UserID, notBefore time.Time) (*domain.Artefact, error) {
	a, err := scanArtefact(r.db.QueryRow(ctx, `SELECT `+artefactCols+` FROM artefacts_artefacts a
		WHERE a.id = $1 AND a.owner_id = $2 AND a.deleted_at IS NOT NULL AND a.deleted_at > $3`,
		string(id), string(ownerID), notBefore))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrArtefactNotFound
	}
	if err != nil {
		return nil, wrap("find trashed artefact", err)
	}
	return a, nil
}

func (r *artefactRepository) ListTrashed(ctx context.Context, ownerID domain.UserID, notBefore time.Time) ([]*domain.Artefact, error) {
	return r.listArtefacts(ctx, "list trashed artefacts", `SELECT `+artefactCols+` FROM artefacts_artefacts a
		WHERE a.owner_id = $1 AND a.deleted_at IS NOT NULL AND a.deleted_at > $2
		ORDER BY a.deleted_at DESC`, string(ownerID), notBefore)
}

func (r *artefactRepository) ListTrashedBefore(ctx context.Context, before time.Time, limit int) ([]*domain.Artefact, error) {
	return r.listArtefacts(ctx, "list expired trash", `SELECT `+artefactCols+` FROM artefacts_artefacts a
		WHERE a.deleted_at IS NOT NULL AND a.deleted_at <= $1
		ORDER BY a.deleted_at LIMIT $2`, before, limit)
}

func (r *artefactRepository) ListPublicWriteExpiring(ctx context.Context, from, to time.Time, limit int) ([]*domain.Artefact, error) {
	return r.listArtefacts(ctx, "list expiring public writes", `SELECT `+artefactCols+` FROM artefacts_artefacts a
		WHERE a.deleted_at IS NULL AND a.public_access = 'contribute'
		  AND `+publicModeSQL+` = 'all'
		  AND a.public_access_expires_at > $1 AND a.public_access_expires_at <= $2
		ORDER BY a.public_access_expires_at LIMIT $3`, from, to, limit)
}

func (r *artefactRepository) listArtefacts(ctx context.Context, op, query string, args ...any) ([]*domain.Artefact, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, wrap(op, err)
	}
	defer rows.Close()
	var out []*domain.Artefact
	for rows.Next() {
		a, err := scanArtefact(rows)
		if err != nil {
			return nil, wrap(op, err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func roleFromRank(rank int) domain.Role {
	switch rank {
	case 4:
		return domain.RoleOwner
	case 3:
		return domain.RoleEditor
	case 2:
		return domain.RoleContribute
	case 1:
		return domain.RoleRead
	default:
		return domain.RoleNone
	}
}

func (r *artefactRepository) DetachFolder(ctx context.Context, folderID domain.FolderID, ownerID domain.UserID) error {
	_, err := r.db.Exec(ctx, `UPDATE artefacts_artefacts SET folder_id = NULL WHERE folder_id = $1 AND owner_id = $2`, string(folderID), string(ownerID))
	if err != nil {
		return wrap("detach folder", err)
	}
	return nil
}

func (r *artefactRepository) CreateVersion(ctx context.Context, v *domain.ArtefactVersion) error {
	var pages []byte
	if len(v.Pages()) > 0 {
		raw, err := json.Marshal(v.Pages())
		if err != nil {
			return wrap("marshal pages", err)
		}
		pages = raw
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_versions (id, artefact_id, version_num, message, created_by, total_size_bytes, file_count, created_at, label, pages)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		string(v.ID()), string(v.ArtefactID()), v.VersionNum(), v.Message(), string(v.CreatedBy()),
		v.TotalSizeBytes(), v.FileCount(), v.CreatedAt(), v.Label(), pages,
	)
	if err != nil {
		return wrap("create version", err)
	}
	return nil
}

const versionCols = `id, artefact_id, version_num, message, created_by, total_size_bytes, file_count, created_at, label, pages`

func scanVersion(row pgx.Row) (*domain.ArtefactVersion, error) {
	var (
		id, artID, msg, createdBy, label string
		vNum, fileCount                  int
		totalSize                        int64
		created                          time.Time
		rawPages                         []byte
	)
	if err := row.Scan(&id, &artID, &vNum, &msg, &createdBy, &totalSize, &fileCount, &created, &label, &rawPages); err != nil {
		return nil, err
	}
	var pages []domain.Page
	if len(rawPages) > 0 {
		if err := json.Unmarshal(rawPages, &pages); err != nil {
			return nil, err
		}
	}
	return domain.ReconstituteArtefactVersion(
		domain.VersionID(id), domain.ArtefactID(artID), vNum, msg, domain.UserID(createdBy), totalSize, fileCount, created,
	).WithLabel(label).WithPages(pages), nil
}

func (r *artefactRepository) SetVersionLabel(ctx context.Context, artefactID domain.ArtefactID, versionNum int, label string) (*domain.ArtefactVersion, error) {
	v, err := scanVersion(r.db.QueryRow(ctx, `
		UPDATE artefacts_versions SET label = $3
		WHERE artefact_id = $1 AND version_num = $2
		RETURNING `+versionCols, string(artefactID), versionNum, label))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrVersionNotFound
	}
	if err != nil {
		return nil, wrap("set version label", err)
	}
	return v, nil
}

func (r *artefactRepository) FindVersion(ctx context.Context, artefactID domain.ArtefactID, versionNum int) (*domain.ArtefactVersion, error) {
	v, err := scanVersion(r.db.QueryRow(ctx, `
		SELECT `+versionCols+`
		FROM artefacts_versions WHERE artefact_id = $1 AND version_num = $2`, string(artefactID), versionNum))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrVersionNotFound
	}
	if err != nil {
		return nil, wrap("find version", err)
	}
	return v, nil
}

func (r *artefactRepository) ListVersions(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.ArtefactVersion, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+versionCols+`
		FROM artefacts_versions WHERE artefact_id = $1 ORDER BY version_num DESC`, string(artefactID))
	if err != nil {
		return nil, wrap("list versions", err)
	}
	defer rows.Close()
	var out []*domain.ArtefactVersion
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, wrap("scan version", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// --- Shares ---

type shareRepository struct{ db DBTX }

func NewShareRepository(db DBTX) sharerepo.ShareRepository { return &shareRepository{db: db} }

func (r *shareRepository) Upsert(ctx context.Context, s *domain.Share) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_shares (id, artefact_id, principal_type, principal_id, principal_label, role, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (artefact_id, principal_type, principal_id) DO UPDATE SET
			principal_label = EXCLUDED.principal_label,
			role = EXCLUDED.role,
			updated_at = EXCLUDED.updated_at`,
		string(s.ID()), string(s.ArtefactID()), string(s.PrincipalType()), s.PrincipalID(), s.PrincipalLabel(),
		string(s.Role()), string(s.CreatedBy()), s.CreatedAt(), s.UpdatedAt(),
	)
	if err != nil {
		return wrap("upsert share", err)
	}
	return nil
}

func (r *shareRepository) Delete(ctx context.Context, artefactID domain.ArtefactID, principalType domain.PrincipalType, principalID string) error {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM artefacts_shares WHERE artefact_id = $1 AND principal_type = $2 AND principal_id = $3`,
		string(artefactID), string(principalType), principalID)
	if err != nil {
		return wrap("delete share", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrShareNotFound
	}
	return nil
}

func (r *shareRepository) ListByArtefact(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.Share, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, artefact_id, principal_type, principal_id, principal_label, role, created_by, created_at, updated_at
		FROM artefacts_shares WHERE artefact_id = $1 ORDER BY created_at ASC`, string(artefactID))
	if err != nil {
		return nil, wrap("list shares", err)
	}
	defer rows.Close()
	var out []*domain.Share
	for rows.Next() {
		var (
			id, artID, pType, pID, pLabel, role, createdBy string
			created, updated                               time.Time
		)
		if err := rows.Scan(&id, &artID, &pType, &pID, &pLabel, &role, &createdBy, &created, &updated); err != nil {
			return nil, wrap("scan share", err)
		}
		out = append(out, domain.ReconstituteShare(
			domain.ShareID(id), domain.ArtefactID(artID), domain.PrincipalType(pType),
			pID, pLabel, domain.Role(role), domain.UserID(createdBy), created, updated,
		))
	}
	return out, rows.Err()
}

// --- FileStore (PostgreSQL default, swappable for S3/MinIO) ---

type pgFileStore struct{ db DBTX }

func NewFileStore(db DBTX) filestore.FileStore { return &pgFileStore{db: db} }

func (s *pgFileStore) PutVersionFiles(ctx context.Context, versionID domain.VersionID, files []domain.ArtefactFile) error {
	for _, f := range files {
		if _, err := s.db.Exec(ctx, `
			INSERT INTO artefacts_blobs (sha256, content, size_bytes)
			VALUES ($1, $2, $3)
			ON CONFLICT (sha256) DO UPDATE SET sha256 = EXCLUDED.sha256`,
			f.SHA256, f.Content, f.SizeBytes,
		); err != nil {
			return wrap("put blob", err)
		}
		if _, err := s.db.Exec(ctx, `
			INSERT INTO artefacts_version_files (version_id, path, mime_type, size_bytes, sha256, generated_from)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))`,
			string(versionID), f.Path, f.MIMEType, f.SizeBytes, f.SHA256, f.GeneratedFrom,
		); err != nil {
			return wrap("put version file", err)
		}
	}
	return nil
}

func (s *pgFileStore) ListVersionFiles(ctx context.Context, versionID domain.VersionID) ([]domain.ArtefactFile, error) {
	rows, err := s.db.Query(ctx, `
		SELECT f.path, f.mime_type, b.content, f.size_bytes, f.sha256, COALESCE(f.generated_from, '')
		FROM artefacts_version_files f
		JOIN artefacts_blobs b ON b.sha256 = f.sha256
		WHERE f.version_id = $1 ORDER BY f.path ASC`, string(versionID))
	if err != nil {
		return nil, wrap("list version files", err)
	}
	defer rows.Close()
	var out []domain.ArtefactFile
	for rows.Next() {
		var f domain.ArtefactFile
		if err := rows.Scan(&f.Path, &f.MIMEType, &f.Content, &f.SizeBytes, &f.SHA256, &f.GeneratedFrom); err != nil {
			return nil, wrap("scan version file", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *pgFileStore) GetVersionFile(ctx context.Context, versionID domain.VersionID, filePath string) (domain.ArtefactFile, error) {
	var f domain.ArtefactFile
	err := s.db.QueryRow(ctx, `
		SELECT f.path, f.mime_type, b.content, f.size_bytes, f.sha256, COALESCE(f.generated_from, '')
		FROM artefacts_version_files f
		JOIN artefacts_blobs b ON b.sha256 = f.sha256
		WHERE f.version_id = $1 AND f.path = $2`, string(versionID), filePath).
		Scan(&f.Path, &f.MIMEType, &f.Content, &f.SizeBytes, &f.SHA256, &f.GeneratedFrom)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ArtefactFile{}, domain.ErrFileNotFound
	}
	if err != nil {
		return domain.ArtefactFile{}, wrap("get version file", err)
	}
	return f, nil
}

func (s *pgFileStore) DeleteVersionFiles(ctx context.Context, versionIDs []domain.VersionID) error {
	if len(versionIDs) == 0 {
		return nil
	}
	ids := make([]string, len(versionIDs))
	for i, id := range versionIDs {
		ids[i] = string(id)
	}
	rows, err := s.db.Query(ctx, `
		DELETE FROM artefacts_version_files WHERE version_id = ANY($1::uuid[])
		RETURNING sha256`, ids)
	if err != nil {
		return wrap("delete version files", err)
	}
	hashes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return wrap("collect deleted blob hashes", err)
	}
	if len(hashes) == 0 {
		return nil
	}
	if _, err := s.db.Exec(ctx, `
		DELETE FROM artefacts_blobs b
		WHERE b.sha256 IN (
			SELECT sha256 FROM artefacts_blobs
			WHERE sha256 = ANY($1::text[])
			  AND NOT EXISTS (SELECT 1 FROM artefacts_version_files f WHERE f.sha256 = artefacts_blobs.sha256)
			FOR UPDATE SKIP LOCKED
		)`, hashes); err != nil {
		return wrap("delete orphan blobs", err)
	}
	return nil
}

// --- Comments ---

type commentRepository struct{ db DBTX }

func NewCommentRepository(db DBTX) commentrepo.CommentRepository { return &commentRepository{db: db} }

func scanComment(row pgx.Row) (*domain.Comment, error) {
	var (
		id, artID, authorID, authorEmail, authorName, body, anchor string
		anchorDataRaw                                              []byte
		resolved                                                   bool
		resolvedBy                                                 *string
		resolvedAt                                                 *time.Time
		created, updated                                           time.Time
		parentID                                                   *string
		mentionsRaw                                                []byte
		page                                                       string
		kind, assigneeName, claimedByName, statusReason            string
		status, assignee, claimedBy                                *string
		claimedAt                                                  *time.Time
		resolvedVersion                                            *int
	)
	if err := row.Scan(&id, &artID, &authorID, &authorEmail, &authorName, &body, &anchor, &anchorDataRaw, &resolved, &resolvedBy, &resolvedAt, &created, &updated, &parentID, &mentionsRaw, &page,
		&kind, &status, &assignee, &assigneeName, &claimedBy, &claimedByName, &claimedAt, &resolvedVersion, &statusReason); err != nil {
		return nil, err
	}
	var anchorData *domain.CommentAnchor
	if len(anchorDataRaw) > 0 {
		var parsed domain.CommentAnchor
		if err := json.Unmarshal(anchorDataRaw, &parsed); err == nil && parsed.Kind != "" {
			anchorData = &parsed
		}
	}
	var rb *domain.UserID
	if resolvedBy != nil {
		u := domain.UserID(*resolvedBy)
		rb = &u
	}
	c := domain.ReconstituteComment(
		domain.CommentID(id), domain.ArtefactID(artID), domain.UserID(authorID),
		authorEmail, authorName, body, anchor, anchorData,
		resolved, rb, resolvedAt, created, updated,
	)
	if parentID != nil {
		pid := domain.CommentID(*parentID)
		c.RestoreParent(&pid)
	}
	_ = c.SetPage(page)
	if domain.CommentKind(kind) == domain.KindRequest && status != nil && assignee != nil {
		req := domain.ChangeRequest{
			Status: domain.RequestStatus(*status), Assignee: *assignee, AssigneeName: assigneeName,
			ClaimedByName: claimedByName, ClaimedAt: claimedAt, ResolvedVersion: resolvedVersion, StatusReason: statusReason,
		}
		if claimedBy != nil {
			u := domain.UserID(*claimedBy)
			req.ClaimedBy = &u
		}
		c.RestoreRequest(req)
	}
	var mentions []domain.Mention
	if len(mentionsRaw) > 0 && json.Unmarshal(mentionsRaw, &mentions) == nil {
		c.SetMentions(mentions)
	}
	return c, nil
}

type requestColumns struct {
	status, assignee                          *string
	assigneeName, claimedByName, statusReason string
	claimedBy                                 *string
	claimedAt                                 *time.Time
	resolvedVersion                           *int
}

func requestArgs(c *domain.Comment) requestColumns {
	req, ok := c.Request()
	if !ok {
		return requestColumns{}
	}
	status := string(req.Status)
	assignee := req.Assignee
	return requestColumns{
		status: &status, assignee: &assignee, assigneeName: req.AssigneeName,
		claimedBy: optUserID(req.ClaimedBy), claimedByName: req.ClaimedByName, claimedAt: req.ClaimedAt,
		resolvedVersion: req.ResolvedVersion, statusReason: req.StatusReason,
	}
}

func optCommentID(id *domain.CommentID) *string {
	if id == nil {
		return nil
	}
	s := string(*id)
	return &s
}

func optUserID(id *domain.UserID) *string {
	if id == nil {
		return nil
	}
	s := string(*id)
	return &s
}

func (r *commentRepository) Create(ctx context.Context, c *domain.Comment) error {
	var anchorDataJSON []byte
	if c.AnchorData() != nil {
		b, err := json.Marshal(c.AnchorData())
		if err != nil {
			return wrap("marshal comment anchor_data", err)
		}
		anchorDataJSON = b
	}
	mentions := c.Mentions()
	if mentions == nil {
		mentions = []domain.Mention{}
	}
	mentionsJSON, err := json.Marshal(mentions)
	if err != nil {
		return wrap("marshal comment mentions", err)
	}
	rq := requestArgs(c)
	_, err = r.db.Exec(ctx, `
		INSERT INTO artefacts_comments (id, artefact_id, author_id, author_email, author_name, body, anchor, anchor_data, resolved, resolved_by, resolved_at, created_at, updated_at, parent_id, mentions, page,
			kind, status, assignee, assignee_name, claimed_by, claimed_by_name, claimed_at, resolved_version, status_reason)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25)`,
		string(c.ID()), string(c.ArtefactID()), string(c.AuthorID()), c.AuthorEmail(), c.AuthorName(),
		c.Body(), c.Anchor(), anchorDataJSON, c.Resolved(), optUserID(c.ResolvedBy()), c.ResolvedAt(), c.CreatedAt(), c.UpdatedAt(),
		optCommentID(c.ParentID()), mentionsJSON, c.Page(),
		string(c.Kind()), rq.status, rq.assignee, rq.assigneeName, rq.claimedBy, rq.claimedByName, rq.claimedAt, rq.resolvedVersion, rq.statusReason,
	)
	if err != nil {
		return wrap("create comment", err)
	}
	return nil
}

func (r *commentRepository) FindByID(ctx context.Context, artefactID domain.ArtefactID, id domain.CommentID) (*domain.Comment, error) {
	c, err := scanComment(r.db.QueryRow(ctx, `
		SELECT id, artefact_id, author_id, author_email, author_name, body, anchor, anchor_data, resolved, resolved_by, resolved_at, created_at, updated_at, parent_id, mentions, page,
			kind, status, assignee, assignee_name, claimed_by, claimed_by_name, claimed_at, resolved_version, status_reason
		FROM artefacts_comments WHERE artefact_id = $1 AND id = $2`, string(artefactID), string(id)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrCommentNotFound
	}
	if err != nil {
		return nil, wrap("find comment", err)
	}
	return c, nil
}

func (r *commentRepository) ListByArtefact(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.Comment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, artefact_id, author_id, author_email, author_name, body, anchor, anchor_data, resolved, resolved_by, resolved_at, created_at, updated_at, parent_id, mentions, page,
			kind, status, assignee, assignee_name, claimed_by, claimed_by_name, claimed_at, resolved_version, status_reason
		FROM artefacts_comments WHERE artefact_id = $1 ORDER BY created_at ASC`, string(artefactID))
	if err != nil {
		return nil, wrap("list comments", err)
	}
	defer rows.Close()
	var out []*domain.Comment
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, wrap("scan comment", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *commentRepository) ListByArtefacts(ctx context.Context, artefactIDs []domain.ArtefactID) ([]*domain.Comment, error) {
	if len(artefactIDs) == 0 {
		return nil, nil
	}
	ids := make([]string, len(artefactIDs))
	for i, id := range artefactIDs {
		ids[i] = string(id)
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, artefact_id, author_id, author_email, author_name, body, anchor, anchor_data, resolved, resolved_by, resolved_at, created_at, updated_at, parent_id, mentions, page,
			kind, status, assignee, assignee_name, claimed_by, claimed_by_name, claimed_at, resolved_version, status_reason
		FROM artefacts_comments WHERE artefact_id = ANY($1::uuid[]) ORDER BY created_at ASC`, ids)
	if err != nil {
		return nil, wrap("list comments by artefacts", err)
	}
	defer rows.Close()
	var out []*domain.Comment
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, wrap("scan comment", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *commentRepository) Update(ctx context.Context, c *domain.Comment) error {
	rq := requestArgs(c)
	tag, err := r.db.Exec(ctx, `
		UPDATE artefacts_comments
		SET resolved = $1, resolved_by = $2, resolved_at = $3, updated_at = $4,
			status = $7, assignee = $8, assignee_name = $9, claimed_by = $10, claimed_by_name = $11,
			claimed_at = $12, resolved_version = $13, status_reason = $14
		WHERE artefact_id = $5 AND id = $6`,
		c.Resolved(), optUserID(c.ResolvedBy()), c.ResolvedAt(), c.UpdatedAt(),
		string(c.ArtefactID()), string(c.ID()),
		rq.status, rq.assignee, rq.assigneeName, rq.claimedBy, rq.claimedByName, rq.claimedAt, rq.resolvedVersion, rq.statusReason,
	)
	if err != nil {
		return wrap("update comment", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrCommentNotFound
	}
	return nil
}

func (r *commentRepository) UpdateStatus(ctx context.Context, c *domain.Comment, expectedStatus domain.RequestStatus) error {
	rq := requestArgs(c)
	tag, err := r.db.Exec(ctx, `
		UPDATE artefacts_comments
		SET resolved = $1, resolved_by = $2, resolved_at = $3, updated_at = $4,
			status = $7, assignee = $8, assignee_name = $9, claimed_by = $10, claimed_by_name = $11,
			claimed_at = $12, resolved_version = $13, status_reason = $14
		WHERE artefact_id = $5 AND id = $6 AND status = $15`,
		c.Resolved(), optUserID(c.ResolvedBy()), c.ResolvedAt(), c.UpdatedAt(),
		string(c.ArtefactID()), string(c.ID()),
		rq.status, rq.assignee, rq.assigneeName, rq.claimedBy, rq.claimedByName, rq.claimedAt, rq.resolvedVersion, rq.statusReason,
		string(expectedStatus),
	)
	if err != nil {
		return wrap("update comment status", err)
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM artefacts_comments WHERE artefact_id = $1 AND id = $2)`,
			string(c.ArtefactID()), string(c.ID())).Scan(&exists); err != nil {
			return wrap("check comment exists", err)
		}
		if exists {
			return domain.ErrRequestStateConflict
		}
		return domain.ErrCommentNotFound
	}
	return nil
}

func (r *commentRepository) Delete(ctx context.Context, artefactID domain.ArtefactID, id domain.CommentID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM artefacts_comments WHERE artefact_id = $1 AND id = $2`, string(artefactID), string(id))
	if err != nil {
		return wrap("delete comment", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrCommentNotFound
	}
	return nil
}

func (r *commentRepository) SetReaction(ctx context.Context, commentID domain.CommentID, userID domain.UserID, emoji string, on bool, now time.Time) error {
	var err error
	if on {
		_, err = r.db.Exec(ctx, `INSERT INTO artefacts_comment_reactions (comment_id, user_id, emoji, created_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT DO NOTHING`, string(commentID), string(userID), emoji, now)
	} else {
		_, err = r.db.Exec(ctx, `DELETE FROM artefacts_comment_reactions WHERE comment_id = $1 AND user_id = $2 AND emoji = $3`,
			string(commentID), string(userID), emoji)
	}
	if err != nil {
		return wrap("set comment reaction", err)
	}
	return nil
}

func (r *commentRepository) Reactions(ctx context.Context, artefactID domain.ArtefactID, viewer domain.UserID) (map[domain.CommentID][]domain.ReactionSummary, error) {
	rows, err := r.db.Query(ctx, `
		SELECT r.comment_id::text, r.emoji, COUNT(*)::int, BOOL_OR(r.user_id::text = $2)
		FROM artefacts_comment_reactions r JOIN artefacts_comments c ON c.id = r.comment_id
		WHERE c.artefact_id = $1
		GROUP BY r.comment_id, r.emoji
		ORDER BY r.comment_id, MIN(r.created_at)`, string(artefactID), string(viewer))
	if err != nil {
		return nil, wrap("list comment reactions", err)
	}
	defer rows.Close()
	out := map[domain.CommentID][]domain.ReactionSummary{}
	for rows.Next() {
		var id string
		var s domain.ReactionSummary
		if err := rows.Scan(&id, &s.Emoji, &s.Count, &s.Mine); err != nil {
			return nil, wrap("scan comment reaction", err)
		}
		out[domain.CommentID(id)] = append(out[domain.CommentID(id)], s)
	}
	return out, rows.Err()
}
