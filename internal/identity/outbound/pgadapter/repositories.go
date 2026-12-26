package pgadapter

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/oauthrepo"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/patrepo"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/sessionrepo"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/ticketrepo"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/userrepo"
	"github.com/jackc/pgx/v5"
)

// --- Users ---

type userRepository struct{ db DBTX }

func NewUserRepository(db DBTX) userrepo.UserRepository { return &userRepository{db: db} }

func scanUser(row pgx.Row) (*domain.User, error) {
	var (
		id, provider, sub, email, name string
		groups                         []string
		created, updated               time.Time
	)
	if err := row.Scan(&id, &provider, &sub, &email, &name, &groups, &created, &updated); err != nil {
		return nil, err
	}
	return domain.ReconstituteUser(domain.UserID(id), provider, sub, email, name, groups, created, updated), nil
}

func (r *userRepository) Upsert(ctx context.Context, u *domain.User) error {
	groups := u.Groups()
	if groups == nil {
		groups = []string{}
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO identity_users (id, provider, external_sub, email, display_name, groups, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (provider, external_sub) DO UPDATE SET
			email = EXCLUDED.email,
			display_name = EXCLUDED.display_name,
			groups = EXCLUDED.groups,
			updated_at = EXCLUDED.updated_at`,
		string(u.ID()), u.Provider(), u.ExternalSub(), u.Email(), u.DisplayName(), groups, u.CreatedAt(), u.UpdatedAt(),
	)
	if err != nil {
		return wrap("upsert user", err)
	}
	return nil
}

func (r *userRepository) FindByID(ctx context.Context, id domain.UserID) (*domain.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `
		SELECT id, provider, external_sub, email, display_name, groups, created_at, updated_at
		FROM identity_users WHERE id = $1`, string(id)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}
	if err != nil {
		return nil, wrap("find user by id", err)
	}
	return u, nil
}

func (r *userRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `
		SELECT id, provider, external_sub, email, display_name, groups, created_at, updated_at
		FROM identity_users WHERE LOWER(email) = LOWER($1)
		ORDER BY (provider = 'dev') ASC, updated_at DESC, id ASC
		LIMIT 1`, email))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}
	if err != nil {
		return nil, wrap("find user by email", err)
	}
	return u, nil
}

func (r *userRepository) FindByExternal(ctx context.Context, provider, externalSub string) (*domain.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `
		SELECT id, provider, external_sub, email, display_name, groups, created_at, updated_at
		FROM identity_users WHERE provider = $1 AND external_sub = $2`, provider, externalSub))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}
	if err != nil {
		return nil, wrap("find user by external", err)
	}
	return u, nil
}

// likeContains builds a case-insensitive substring pattern, escaping LIKE metacharacters
// so that user input is matched literally.
func likeContains(q string) string {
	q = strings.ReplaceAll(q, `\`, `\\`)
	q = strings.ReplaceAll(q, `%`, `\%`)
	q = strings.ReplaceAll(q, `_`, `\_`)
	return "%" + q + "%"
}

func (r *userRepository) Search(ctx context.Context, query string, limit int) ([]*domain.User, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, provider, external_sub, email, display_name, groups, created_at, updated_at
		FROM identity_users
		WHERE email ILIKE $1 ESCAPE '\' OR display_name ILIKE $1 ESCAPE '\'
		ORDER BY email
		LIMIT $2`, likeContains(query), limit)
	if err != nil {
		return nil, wrap("search users", err)
	}
	defer rows.Close()
	var out []*domain.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, wrap("scan searched user", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("search users rows", err)
	}
	return out, nil
}

func (r *userRepository) ListPage(ctx context.Context, query, afterEmail string, afterID domain.UserID, limit int) ([]*domain.User, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, provider, external_sub, email, display_name, groups, created_at, updated_at
		FROM identity_users
		WHERE ($1 = '' OR email ILIKE $2 ESCAPE '\' OR display_name ILIKE $2 ESCAPE '\')
		  AND ($4 = '' OR (email, id::text) > ($3, $4))
		ORDER BY email, id::text
		LIMIT $5`, query, likeContains(query), afterEmail, string(afterID), limit)
	if err != nil {
		return nil, wrap("list users page", err)
	}
	defer rows.Close()
	var out []*domain.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, wrap("scan listed user", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("list users rows", err)
	}
	return out, nil
}

func (r *userRepository) Count(ctx context.Context, activeSince time.Time) (domain.UserCounts, error) {
	var c domain.UserCounts
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE u.updated_at >= $1
		           OR EXISTS (SELECT 1 FROM identity_sessions s WHERE s.user_id = u.id AND s.created_at >= $1)
		           OR EXISTS (SELECT 1 FROM identity_pats p WHERE p.user_id = u.id AND p.last_used_at >= $1))
		FROM identity_users u`, activeSince).Scan(&c.Total, &c.Active)
	if err != nil {
		return domain.UserCounts{}, wrap("count users", err)
	}
	return c, nil
}

// --- Sessions ---

type sessionRepository struct{ db DBTX }

func NewSessionRepository(db DBTX) sessionrepo.SessionRepository { return &sessionRepository{db: db} }

func (r *sessionRepository) Create(ctx context.Context, s *domain.Session) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO identity_sessions (id, user_id, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5)`,
		string(s.ID()), string(s.UserID()), s.TokenHash(), s.ExpiresAt(), s.CreatedAt(),
	)
	if err != nil {
		return wrap("create session", err)
	}
	return nil
}

func (r *sessionRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*domain.Session, error) {
	var (
		id, uid, hash      string
		expiresAt, created time.Time
	)
	err := r.db.QueryRow(ctx, `
		SELECT id, user_id, token_hash, expires_at, created_at
		FROM identity_sessions WHERE token_hash = $1`, tokenHash).
		Scan(&id, &uid, &hash, &expiresAt, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrSessionNotFound
	}
	if err != nil {
		return nil, wrap("find session", err)
	}
	return domain.ReconstituteSession(domain.SessionID(id), domain.UserID(uid), hash, expiresAt, created), nil
}

func (r *sessionRepository) DeleteByTokenHash(ctx context.Context, tokenHash string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM identity_sessions WHERE token_hash = $1`, tokenHash)
	if err != nil {
		return wrap("delete session", err)
	}
	return nil
}

// --- PATs ---

type patRepository struct{ db DBTX }

func NewPATRepository(db DBTX) patrepo.PATRepository { return &patRepository{db: db} }

func scanPAT(row pgx.Row) (*domain.PersonalAccessToken, error) {
	var (
		id, uid, name, prefix, hash string
		scopes                      []string
		exp, lastUsed, revoked      *time.Time
		created                     time.Time
	)
	if err := row.Scan(&id, &uid, &name, &prefix, &hash, &scopes, &exp, &lastUsed, &revoked, &created); err != nil {
		return nil, err
	}
	return domain.ReconstitutePersonalAccessToken(
		domain.PATID(id), domain.UserID(uid), name, prefix, hash, scopes, exp, lastUsed, revoked, created,
	), nil
}

func (r *patRepository) Create(ctx context.Context, p *domain.PersonalAccessToken) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO identity_pats (id, user_id, name, prefix, token_hash, scopes, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		string(p.ID()), string(p.UserID()), p.Name(), p.Prefix(), p.TokenHash(), p.Scopes(), p.ExpiresAt(), p.CreatedAt(),
	)
	if err != nil {
		return wrap("create pat", err)
	}
	return nil
}

func (r *patRepository) ListByUser(ctx context.Context, userID domain.UserID) ([]*domain.PersonalAccessToken, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, user_id, name, prefix, token_hash, scopes, expires_at, last_used_at, revoked_at, created_at
		FROM identity_pats WHERE user_id = $1 ORDER BY created_at DESC`, string(userID))
	if err != nil {
		return nil, wrap("list pats", err)
	}
	defer rows.Close()
	var out []*domain.PersonalAccessToken
	for rows.Next() {
		p, err := scanPAT(rows)
		if err != nil {
			return nil, wrap("scan pat", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *patRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*domain.PersonalAccessToken, error) {
	p, err := scanPAT(r.db.QueryRow(ctx, `
		SELECT id, user_id, name, prefix, token_hash, scopes, expires_at, last_used_at, revoked_at, created_at
		FROM identity_pats WHERE token_hash = $1`, tokenHash))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrPATNotFound
	}
	if err != nil {
		return nil, wrap("find pat", err)
	}
	return p, nil
}

func (r *patRepository) TouchLastUsed(ctx context.Context, id domain.PATID, at time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE identity_pats SET last_used_at = $1 WHERE id = $2`, at, string(id))
	if err != nil {
		return wrap("touch pat", err)
	}
	return nil
}

func (r *patRepository) Revoke(ctx context.Context, id domain.PATID, userID domain.UserID, at time.Time) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE identity_pats SET revoked_at = $1 WHERE id = $2 AND user_id = $3 AND revoked_at IS NULL`,
		at, string(id), string(userID))
	if err != nil {
		return wrap("revoke pat", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrPATNotFound
	}
	return nil
}

// --- OAuth 2.1 ---

type oauthRepository struct{ db DBTX }

func NewOAuthRepository(db DBTX) oauthrepo.OAuthRepository { return &oauthRepository{db: db} }

func (r *oauthRepository) CreateClient(ctx context.Context, c *domain.OAuthClient) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO identity_oauth_clients (client_id, name, redirect_uris, created_at)
		VALUES ($1, $2, $3, $4)`,
		c.ClientID(), c.Name(), c.RedirectURIs(), c.CreatedAt(),
	)
	if err != nil {
		return wrap("create oauth client", err)
	}
	return nil
}

func (r *oauthRepository) FindClient(ctx context.Context, clientID string) (*domain.OAuthClient, error) {
	var (
		cid, name string
		uris      []string
		created   time.Time
	)
	err := r.db.QueryRow(ctx, `
		SELECT client_id, name, redirect_uris, created_at
		FROM identity_oauth_clients WHERE client_id = $1`, clientID).
		Scan(&cid, &name, &uris, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrOAuthClientNotFound
	}
	if err != nil {
		return nil, wrap("find oauth client", err)
	}
	return domain.ReconstituteOAuthClient(cid, name, uris, created), nil
}

func (r *oauthRepository) CreateAuthCode(ctx context.Context, c *domain.OAuthAuthCode) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO identity_oauth_codes (code_hash, client_id, user_id, redirect_uri, code_challenge, scopes, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		c.CodeHash(), c.ClientID(), string(c.UserID()), c.RedirectURI(), c.CodeChallenge(), c.Scopes(), c.ExpiresAt(), c.CreatedAt(),
	)
	if err != nil {
		return wrap("create oauth code", err)
	}
	return nil
}

func (r *oauthRepository) ConsumeAuthCode(ctx context.Context, codeHash string, now time.Time) (*domain.OAuthAuthCode, error) {
	var (
		hash, cid, uid, uri, challenge string
		scopes                         []string
		expiresAt, created             time.Time
		usedAt                         *time.Time
	)
	err := r.db.QueryRow(ctx, `
		UPDATE identity_oauth_codes
		SET used_at = $1
		WHERE code_hash = $2 AND used_at IS NULL AND expires_at > $1
		RETURNING code_hash, client_id, user_id, redirect_uri, code_challenge, scopes, expires_at, used_at, created_at`,
		now, codeHash).
		Scan(&hash, &cid, &uid, &uri, &challenge, &scopes, &expiresAt, &usedAt, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrInvalidAuthCode
	}
	if err != nil {
		return nil, wrap("consume oauth code", err)
	}
	return domain.ReconstituteOAuthAuthCode(hash, cid, domain.UserID(uid), uri, challenge, scopes, expiresAt, usedAt, created), nil
}

func (r *oauthRepository) CreateAccessToken(ctx context.Context, tok *domain.OAuthAccessToken) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO identity_oauth_tokens (token_hash, client_id, user_id, scopes, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		tok.TokenHash(), tok.ClientID(), string(tok.UserID()), tok.Scopes(), tok.ExpiresAt(), tok.CreatedAt(),
	)
	if err != nil {
		return wrap("create oauth token", err)
	}
	return nil
}

func (r *oauthRepository) FindAccessTokenByHash(ctx context.Context, tokenHash string) (*domain.OAuthAccessToken, error) {
	var (
		hash, cid, uid     string
		scopes             []string
		expiresAt, created time.Time
		revokedAt          *time.Time
	)
	err := r.db.QueryRow(ctx, `
		SELECT token_hash, client_id, user_id, scopes, expires_at, revoked_at, created_at
		FROM identity_oauth_tokens WHERE token_hash = $1`, tokenHash).
		Scan(&hash, &cid, &uid, &scopes, &expiresAt, &revokedAt, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrInvalidToken
	}
	if err != nil {
		return nil, wrap("find oauth token", err)
	}
	return domain.ReconstituteOAuthAccessToken(hash, cid, domain.UserID(uid), scopes, expiresAt, revokedAt, created), nil
}

// --- Render Tickets & Render Sessions ---

type ticketRepository struct{ db DBTX }

func NewTicketRepository(db DBTX) ticketrepo.TicketRepository { return &ticketRepository{db: db} }

func (r *ticketRepository) CreateTicket(ctx context.Context, tk *domain.RenderTicket) error {
	groups := tk.UserGroups()
	if groups == nil {
		groups = []string{}
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO identity_render_tickets (id, token_hash, user_id, user_email, user_display_name, user_groups, artefact_id, role, expires_at, created_at, version_num, own_role)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		string(tk.ID()), tk.TokenHash(), string(tk.UserID()), tk.UserEmail(), tk.UserDisplayName(), groups, tk.ArtefactID(), tk.Role(), tk.ExpiresAt(), tk.CreatedAt(), tk.VersionNum(), tk.OwnRole(),
	)
	if err != nil {
		return wrap("create render ticket", err)
	}
	return nil
}

func (r *ticketRepository) ConsumeTicket(ctx context.Context, tokenHash, artefactID string, now time.Time) (*domain.RenderTicket, error) {
	var (
		id, hash, uid, email, displayName, artID, role string
		ownRole                                        string
		groups                                         []string
		expiresAt, created                             time.Time
		usedAt                                         *time.Time
		versionNum                                     int
	)
	err := r.db.QueryRow(ctx, `
		UPDATE identity_render_tickets
		SET used_at = $1
		WHERE token_hash = $2 AND artefact_id = $3 AND used_at IS NULL AND expires_at > $1
		RETURNING id, token_hash, user_id, user_email, user_display_name, user_groups, artefact_id, role, expires_at, used_at, created_at, version_num, own_role`,
		now, tokenHash, artefactID).
		Scan(&id, &hash, &uid, &email, &displayName, &groups, &artID, &role, &expiresAt, &usedAt, &created, &versionNum, &ownRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrTicketInvalid
	}
	if err != nil {
		return nil, wrap("consume render ticket", err)
	}
	tk := domain.ReconstituteRenderTicket(domain.TicketID(id), hash, domain.UserID(uid), artID, role, expiresAt, usedAt, created)
	tk.SetUserSnapshot(email, displayName, groups)
	tk.PinVersion(versionNum)
	tk.RestoreOwnRole(ownRole)
	return tk, nil
}

func (r *ticketRepository) CreateRenderSession(ctx context.Context, s *domain.RenderSession) error {
	groups := s.UserGroups()
	if groups == nil {
		groups = []string{}
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO identity_render_sessions (id, user_id, user_email, user_display_name, user_groups, artefact_id, role, cookie_hash, tab_token_hash, expires_at, created_at, version_num, anon_binding, own_role)
		VALUES ($1, NULLIF($2, '')::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		string(s.ID()), string(s.UserID()), s.UserEmail(), s.UserDisplayName(), groups, s.ArtefactID(), s.Role(), s.CookieHash(), s.TabTokenHash(), s.ExpiresAt(), s.CreatedAt(), s.VersionNum(), s.AnonBinding(), s.OwnRole(),
	)
	if err != nil {
		return wrap("create render session", err)
	}
	return nil
}

func (r *ticketRepository) FindRenderSessionByCookieHash(ctx context.Context, cookieHash, artefactID string) (*domain.RenderSession, error) {
	var (
		id, uid, email, displayName, artID, role, ch, th string
		binding, ownRole                                 string
		groups                                           []string
		expiresAt, created                               time.Time
		versionNum                                       int
	)
	err := r.db.QueryRow(ctx, `
		SELECT id, COALESCE(user_id::text, ''), user_email, user_display_name, user_groups, artefact_id, role, cookie_hash, tab_token_hash, expires_at, created_at, version_num, anon_binding, own_role
		FROM identity_render_sessions WHERE cookie_hash = $1 AND artefact_id = $2`,
		cookieHash, artefactID).
		Scan(&id, &uid, &email, &displayName, &groups, &artID, &role, &ch, &th, &expiresAt, &created, &versionNum, &binding, &ownRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrInvalidToken
	}
	if err != nil {
		return nil, wrap("find render session by cookie", err)
	}
	sess := domain.ReconstituteRenderSession(domain.RenderSessionID(id), domain.UserID(uid), artID, role, ch, th, expiresAt, created)
	sess.SetUserSnapshot(email, displayName, groups)
	sess.PinVersion(versionNum)
	sess.RestoreAnonBinding(binding)
	sess.RestoreOwnRole(ownRole)
	return sess, nil
}

func (r *ticketRepository) FindRenderSessionByTabTokenHash(ctx context.Context, tabTokenHash, artefactID string) (*domain.RenderSession, error) {
	var (
		id, uid, email, displayName, artID, role, ch, th string
		binding, ownRole                                 string
		groups                                           []string
		expiresAt, created                               time.Time
		versionNum                                       int
	)
	err := r.db.QueryRow(ctx, `
		SELECT id, COALESCE(user_id::text, ''), user_email, user_display_name, user_groups, artefact_id, role, cookie_hash, tab_token_hash, expires_at, created_at, version_num, anon_binding, own_role
		FROM identity_render_sessions WHERE tab_token_hash = $1 AND artefact_id = $2`,
		tabTokenHash, artefactID).
		Scan(&id, &uid, &email, &displayName, &groups, &artID, &role, &ch, &th, &expiresAt, &created, &versionNum, &binding, &ownRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrInvalidToken
	}
	if err != nil {
		return nil, wrap("find render session by tab token", err)
	}
	sess := domain.ReconstituteRenderSession(domain.RenderSessionID(id), domain.UserID(uid), artID, role, ch, th, expiresAt, created)
	sess.SetUserSnapshot(email, displayName, groups)
	sess.PinVersion(versionNum)
	sess.RestoreAnonBinding(binding)
	sess.RestoreOwnRole(ownRole)
	return sess, nil
}

// PurgeExpiredAuthRows deletes expired rows from session, OAuth, SAML, and render auth tables.
// Intended to be invoked periodically on the backend pod only.
func PurgeExpiredAuthRows(ctx context.Context, db DBTX, now time.Time) (int64, error) {
	stmts := []string{
		`DELETE FROM identity_sessions WHERE expires_at < $1`,
		`DELETE FROM identity_oauth_codes WHERE expires_at < $1`,
		`DELETE FROM identity_oauth_tokens WHERE expires_at < $1`,
		`DELETE FROM identity_render_tickets WHERE expires_at < $1`,
		`DELETE FROM identity_render_sessions WHERE expires_at < $1`,
		`DELETE FROM identity_saml_requests WHERE expires_at < $1`,
		`DELETE FROM identity_saml_replays WHERE expires_at < $1`,
	}
	var total int64
	for _, stmt := range stmts {
		tag, err := db.Exec(ctx, stmt, now)
		if err != nil {
			return total, wrap("purge expired auth rows", err)
		}
		total += tag.RowsAffected()
	}
	tag, err := db.Exec(ctx, `
		DELETE FROM identity_oauth_clients c
		WHERE c.created_at < $1
		  AND NOT EXISTS (SELECT 1 FROM identity_oauth_codes oc WHERE oc.client_id = c.client_id)
		  AND NOT EXISTS (SELECT 1 FROM identity_oauth_tokens ot WHERE ot.client_id = c.client_id)`,
		now.Add(-30*24*time.Hour))
	if err != nil {
		return total, wrap("purge unused oauth clients", err)
	}
	total += tag.RowsAffected()
	return total, nil
}
