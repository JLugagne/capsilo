// Package app implements the renderer use-case port.
package app

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/logger"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/usecases/renderuc"
)

type Deps struct {
	Identity  identityport.Identity
	Artefacts artefactport.Artefacts
	// Unlock signs the cookies that remember a public link password; the zero value
	// turns the feature off (visitors type the password after every reload).
	Unlock domain.UnlockKeys
	// Now defaults to time.Now.
	Now func() time.Time
}

type App struct {
	identity  identityport.Identity
	artefacts artefactport.Artefacts
	unlock    domain.UnlockKeys
	now       func() time.Time
}

var _ renderuc.RenderService = (*App)(nil)

func New(d Deps) *App {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	return &App{identity: d.Identity, artefacts: d.Artefacts, unlock: d.Unlock, now: now}
}

func (a *App) ExchangeTicket(ctx context.Context, rawTicket, artefactID string) (identityport.ExchangedTokens, error) {
	tokens, err := a.identity.ExchangeTicket(ctx, rawTicket, artefactID)
	if err != nil {
		return identityport.ExchangedTokens{}, err
	}
	if tokens.Session, err = a.admit(ctx, tokens.Session, artefactID); err != nil {
		return identityport.ExchangedTokens{}, err
	}
	a.recordView(ctx, artefactID)
	return tokens, nil
}

func (a *App) ExchangeAnonymous(ctx context.Context, artefactID, password string) (identityport.ExchangedTokens, domain.PublicUnlock, error) {
	gate, err := a.artefacts.VerifyPublicPassword(ctx, artefactID, password)
	if err != nil {
		if errors.Is(err, domain.ErrPasswordRequired) || errors.Is(err, domain.ErrPasswordInvalid) {
			return identityport.ExchangedTokens{}, domain.PublicUnlock{}, err
		}
		return identityport.ExchangedTokens{}, domain.PublicUnlock{}, domain.ErrUnauthorized
	}
	if !publicLevel(gate.Level) {
		return identityport.ExchangedTokens{}, domain.PublicUnlock{}, domain.ErrUnauthorized
	}
	tokens := identityport.ExchangedTokens{Session: identityport.Session{ArtefactID: artefactID, Role: gate.Level}}
	var unlock domain.PublicUnlock
	if gate.Binding != "" {
		if tokens, err = a.identity.OpenAnonymousSession(ctx, artefactID, gate.Level, gate.Binding); err != nil {
			return identityport.ExchangedTokens{}, domain.PublicUnlock{}, err
		}
		unlock = a.signUnlock(artefactID, gate)
	}
	a.recordView(ctx, artefactID)
	return tokens, unlock, nil
}

func (a *App) signUnlock(artefactID string, gate artefactport.PublicGate) domain.PublicUnlock {
	now := a.now()
	maxAge := domain.PublicUnlockMaxAge
	if !gate.ExpiresAt.IsZero() {
		maxAge = min(maxAge, gate.ExpiresAt.Sub(now))
	}
	maxAge = maxAge.Truncate(time.Second)
	if maxAge < time.Second {
		return domain.PublicUnlock{}
	}
	token := a.unlock.Sign(artefactID, gate.Binding, now.Add(maxAge))
	if token == "" {
		return domain.PublicUnlock{}
	}
	return domain.PublicUnlock{Token: token, MaxAge: maxAge}
}

func (a *App) ExchangeUnlock(ctx context.Context, artefactID, rawUnlock string) (identityport.ExchangedTokens, error) {
	token, ok := a.unlock.Open(rawUnlock, artefactID, a.now())
	if !ok {
		return identityport.ExchangedTokens{}, domain.ErrUnlockInvalid
	}
	gate, err := a.artefacts.PublicGate(ctx, artefactID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return identityport.ExchangedTokens{}, domain.ErrUnlockInvalid
		}
		return identityport.ExchangedTokens{}, domain.ErrUnauthorized
	}
	if !publicLevel(gate.Level) || !a.unlock.Binds(token, gate.Binding) {
		return identityport.ExchangedTokens{}, domain.ErrUnlockInvalid
	}
	tokens, err := a.identity.OpenAnonymousSession(ctx, artefactID, gate.Level, gate.Binding)
	if err != nil {
		return identityport.ExchangedTokens{}, err
	}
	a.recordView(ctx, artefactID)
	return tokens, nil
}

func (a *App) recordView(ctx context.Context, artefactID string) {
	if err := a.artefacts.RecordView(ctx, artefactID); err != nil {
		logger.FromContext(ctx).Warn("renderer: record view failed", slog.Any("error", err), slog.String("artefact_id", artefactID))
	}
}

func (a *App) ValidateCookie(ctx context.Context, rawCookie, artefactID string) (identityport.Session, error) {
	sess, err := a.identity.ValidateCookie(ctx, rawCookie, artefactID)
	if err != nil {
		return identityport.Session{}, err
	}
	return a.admit(ctx, sess, artefactID)
}

func clampPinned(sess identityport.Session) identityport.Session {
	if sess.VersionNum > 0 {
		sess.Role = "read"
	}
	return sess
}

func publicLevel(level string) bool { return level == "read" || level == "contribute" }

var roleRanks = map[string]int{"none": 0, "read": 1, "contribute": 2, "editor": 3, "owner": 4}

// admit re-checks a validated session on every use: pinned sessions are clamped to read;
// an anonymous (password) session needs the public link still active AND the very
// password it was opened with, at the public role in force now; a signed-in session
// above the user's own role keeps the extra role only while the link is open without a
// password, and never beyond the role it was opened with.
func (a *App) admit(ctx context.Context, sess identityport.Session, artefactID string) (identityport.Session, error) {
	sess = clampPinned(sess)
	if sess.UserID != "" {
		return a.admitSignedIn(ctx, sess, artefactID)
	}
	gate, err := a.artefacts.PublicGate(ctx, artefactID)
	if err != nil || !publicLevel(gate.Level) || sess.AnonBinding == "" ||
		subtle.ConstantTimeCompare([]byte(gate.Binding), []byte(sess.AnonBinding)) != 1 {
		return identityport.Session{}, domain.ErrUnauthorized
	}
	sess.Role = gate.Level
	sess.VersionNum = 0
	return sess, nil
}

func (a *App) admitSignedIn(ctx context.Context, sess identityport.Session, artefactID string) (identityport.Session, error) {
	own, recorded := roleRanks[sess.OwnRole]
	if sess.OwnRole == "" || !recorded {
		return sess, nil
	}
	if own >= roleRanks[sess.Role] {
		return sess, nil
	}
	role := sess.OwnRole
	if gate, err := a.artefacts.PublicGate(ctx, artefactID); err == nil && publicLevel(gate.Level) && gate.Binding == "" {
		public := gate.Level
		if roleRanks[public] > roleRanks[sess.Role] {
			public = sess.Role
		}
		if roleRanks[public] > own {
			role = public
		}
	}
	if role == "none" {
		return identityport.Session{}, domain.ErrUnauthorized
	}
	sess.Role = role
	return sess, nil
}

func (a *App) resolvePublicRole(ctx context.Context, artefactID string) (string, error) {
	lvl, err := a.artefacts.GetPublicAccess(ctx, artefactID)
	if err != nil {
		// Never leak existence of private/unknown artefacts on anonymous renderer requests.
		return "", domain.ErrUnauthorized
	}
	if publicLevel(lvl) {
		return lvl, nil
	}
	return "", domain.ErrUnauthorized
}

func (a *App) resolveTabSession(ctx context.Context, rawTabToken, artefactID string) (identityport.Session, error) {
	if rawTabToken != "" {
		sess, err := a.identity.ValidateTabToken(ctx, rawTabToken, artefactID)
		if err != nil {
			return identityport.Session{}, domain.ErrUnauthorized
		}
		return a.admit(ctx, sess, artefactID)
	}
	pubRole, err := a.resolvePublicRole(ctx, artefactID)
	if err != nil {
		return identityport.Session{}, err
	}
	return identityport.Session{ArtefactID: artefactID, Role: pubRole}, nil
}

func (a *App) ValidateTabToken(ctx context.Context, rawTabToken, artefactID string) (identityport.Session, error) {
	return a.resolveTabSession(ctx, rawTabToken, artefactID)
}

func (a *App) ServeFile(ctx context.Context, rawCookie, artefactID, filePath string) (artefactport.File, error) {
	versionNum := 0
	if rawCookie != "" {
		sess, err := a.ValidateCookie(ctx, rawCookie, artefactID)
		if err != nil {
			return artefactport.File{}, domain.ErrUnauthorized
		}
		versionNum = sess.VersionNum
	} else {
		if _, err := a.resolvePublicRole(ctx, artefactID); err != nil {
			return artefactport.File{}, err
		}
	}
	return a.artefacts.GetFile(ctx, artefactID, filePath, versionNum)
}

func (a *App) SessionPages(ctx context.Context, sess identityport.Session, artefactID string) ([]artefactport.Page, error) {
	return a.artefacts.GetPages(ctx, artefactID, sess.VersionNum)
}

func (a *App) SessionTitle(ctx context.Context, sess identityport.Session, artefactID string) (string, error) {
	return a.artefacts.GetTitle(ctx, artefactID, sess.VersionNum)
}

func (a *App) DocDBStats(ctx context.Context, rawTabToken, artefactID string) (artefactport.DocDBStats, error) {
	if _, err := a.resolveTabSession(ctx, rawTabToken, artefactID); err != nil {
		return artefactport.DocDBStats{}, err
	}
	return a.artefacts.DocDBStats(ctx, artefactID)
}

func (a *App) ResolveViewer(ctx context.Context, auth renderuc.TabAuth, artefactID string) (domain.Viewer, error) {
	sess, err := a.resolveTabSession(ctx, auth.Token, artefactID)
	if err != nil {
		return domain.Viewer{}, err
	}
	v := domain.Viewer{Role: sess.Role, Principal: sess.UserID, DisplayName: sess.DisplayName, Authenticated: sess.UserID != ""}
	if !v.Authenticated {
		v.Principal = domain.AnonPrincipal(artefactID, auth.AnonKey)
	}
	return v, nil
}

func (a *App) DocumentChange(ctx context.Context, artefactID, collection, docID string, withDocument bool) (artefactport.Change, error) {
	return a.artefacts.DocumentChange(ctx, artefactID, collection, docID, withDocument)
}

func (a *App) resolveCaller(ctx context.Context, auth renderuc.TabAuth, artefactID string) (artefactport.Caller, error) {
	sess, err := a.resolveTabSession(ctx, auth.Token, artefactID)
	if err != nil {
		return artefactport.Caller{}, err
	}
	principal := sess.UserID
	if principal == "" {
		principal = domain.AnonPrincipal(artefactID, auth.AnonKey)
	}
	return artefactport.Caller{Role: sess.Role, Principal: principal}, nil
}

func (a *App) AuthorizeWrite(ctx context.Context, auth renderuc.TabAuth, artefactID string) error {
	caller, err := a.resolveCaller(ctx, auth, artefactID)
	if err != nil {
		return err
	}
	if roleRanks[caller.Role] < roleRanks["contribute"] {
		return domain.ErrForbidden
	}
	return nil
}

func (a *App) ListDocuments(ctx context.Context, auth renderuc.TabAuth, artefactID, collection string, opts artefactport.ListOptions) ([]artefactport.Document, error) {
	caller, err := a.resolveCaller(ctx, auth, artefactID)
	if err != nil {
		return nil, err
	}
	return a.artefacts.ListDocuments(ctx, artefactID, caller, collection, opts)
}

func (a *App) QueryDocuments(ctx context.Context, auth renderuc.TabAuth, artefactID, collection string, spec artefactport.QuerySpec) (artefactport.QueryResult, error) {
	caller, err := a.resolveCaller(ctx, auth, artefactID)
	if err != nil {
		return artefactport.QueryResult{}, err
	}
	return a.artefacts.QueryDocuments(ctx, artefactID, caller, collection, spec)
}

func (a *App) GetDocument(ctx context.Context, auth renderuc.TabAuth, artefactID, collection, docID string) (artefactport.Document, error) {
	caller, err := a.resolveCaller(ctx, auth, artefactID)
	if err != nil {
		return artefactport.Document{}, err
	}
	return a.artefacts.GetDocument(ctx, artefactID, caller, collection, docID)
}

func (a *App) PutDocument(ctx context.Context, auth renderuc.TabAuth, artefactID, collection, docID string, data json.RawMessage, expectedVersion *int) (artefactport.Document, error) {
	caller, err := a.resolveCaller(ctx, auth, artefactID)
	if err != nil {
		return artefactport.Document{}, err
	}
	return a.artefacts.PutDocument(ctx, artefactID, caller, collection, docID, data, expectedVersion)
}

func (a *App) DeleteDocument(ctx context.Context, auth renderuc.TabAuth, artefactID, collection, docID string) error {
	caller, err := a.resolveCaller(ctx, auth, artefactID)
	if err != nil {
		return err
	}
	return a.artefacts.DeleteDocument(ctx, artefactID, caller, collection, docID)
}

func (a *App) LoadCRDT(ctx context.Context, auth renderuc.TabAuth, artefactID, name string, since int64) (artefactport.CRDTState, error) {
	if _, err := a.resolveCaller(ctx, auth, artefactID); err != nil {
		return artefactport.CRDTState{}, err
	}
	return a.artefacts.LoadCRDT(ctx, artefactID, name, since)
}

func (a *App) AppendCRDT(ctx context.Context, auth renderuc.TabAuth, artefactID, name string, update []byte) (artefactport.CRDTAppend, error) {
	caller, err := a.resolveCaller(ctx, auth, artefactID)
	if err != nil {
		return artefactport.CRDTAppend{}, err
	}
	return a.artefacts.AppendCRDT(ctx, artefactID, caller, name, update)
}

func (a *App) CompactCRDT(ctx context.Context, auth renderuc.TabAuth, artefactID, name string, snapshot []byte, uptoSeq int64) error {
	caller, err := a.resolveCaller(ctx, auth, artefactID)
	if err != nil {
		return err
	}
	return a.artefacts.CompactCRDT(ctx, artefactID, caller, name, snapshot, uptoSeq)
}

func (a *App) CRDTUpdate(ctx context.Context, artefactID, name string, seq int64) ([]byte, error) {
	return a.artefacts.CRDTUpdate(ctx, artefactID, name, seq)
}

func fileCaller(sess identityport.Session) artefactport.FileCaller {
	return artefactport.FileCaller{Role: sess.Role, UserID: sess.UserID, DisplayName: sess.DisplayName}
}

func (a *App) resolveFileCaller(ctx context.Context, auth renderuc.TabAuth, artefactID string) (artefactport.FileCaller, error) {
	sess, err := a.resolveTabSession(ctx, auth.Token, artefactID)
	if err != nil {
		return artefactport.FileCaller{}, err
	}
	return fileCaller(sess), nil
}

func (a *App) UploadVisitorFile(ctx context.Context, auth renderuc.TabAuth, artefactID, bucket, name string, data []byte) (artefactport.VisitorFile, error) {
	caller, err := a.resolveFileCaller(ctx, auth, artefactID)
	if err != nil {
		return artefactport.VisitorFile{}, err
	}
	if caller.UserID == "" {
		return artefactport.VisitorFile{}, domain.ErrSignInRequired
	}
	return a.artefacts.UploadVisitorFile(ctx, artefactID, caller, bucket, name, data)
}

func (a *App) ListVisitorFiles(ctx context.Context, auth renderuc.TabAuth, artefactID, bucket string, opts artefactport.FileListOptions) (artefactport.FileList, error) {
	caller, err := a.resolveFileCaller(ctx, auth, artefactID)
	if err != nil {
		return artefactport.FileList{}, err
	}
	return a.artefacts.ListVisitorFiles(ctx, artefactID, caller, bucket, opts)
}

func (a *App) GetVisitorFile(ctx context.Context, auth renderuc.TabAuth, artefactID, bucket, fileID string) (artefactport.VisitorFile, error) {
	caller, err := a.resolveFileCaller(ctx, auth, artefactID)
	if err != nil {
		return artefactport.VisitorFile{}, err
	}
	return a.artefacts.GetVisitorFile(ctx, artefactID, caller, bucket, fileID)
}

func (a *App) DeleteVisitorFile(ctx context.Context, auth renderuc.TabAuth, artefactID, bucket, fileID string) error {
	caller, err := a.resolveFileCaller(ctx, auth, artefactID)
	if err != nil {
		return err
	}
	return a.artefacts.DeleteVisitorFile(ctx, artefactID, caller, bucket, fileID)
}

func (a *App) resolveVisitorFileCaller(ctx context.Context, rawAssetToken, artefactID string) (artefactport.FileCaller, error) {
	if rawAssetToken != "" {
		sess, err := a.ValidateCookie(ctx, rawAssetToken, artefactID)
		if err != nil {
			return artefactport.FileCaller{}, domain.ErrUnauthorized
		}
		return fileCaller(sess), nil
	}
	role, err := a.resolvePublicRole(ctx, artefactID)
	if err != nil {
		return artefactport.FileCaller{}, err
	}
	return artefactport.FileCaller{Role: role}, nil
}

func (a *App) ServeVisitorFile(ctx context.Context, rawAssetToken, artefactID, fileID string) (artefactport.VisitorFile, error) {
	caller, err := a.resolveVisitorFileCaller(ctx, rawAssetToken, artefactID)
	if err != nil {
		return artefactport.VisitorFile{}, err
	}
	return a.artefacts.OpenVisitorFile(ctx, artefactID, caller, fileID)
}

func (a *App) StatVisitorFile(ctx context.Context, rawAssetToken, artefactID, fileID string) (artefactport.VisitorFile, error) {
	caller, err := a.resolveVisitorFileCaller(ctx, rawAssetToken, artefactID)
	if err != nil {
		return artefactport.VisitorFile{}, err
	}
	return a.artefacts.StatVisitorFile(ctx, artefactID, caller, fileID)
}

func (a *App) OpenVisitorFileRange(ctx context.Context, rawAssetToken, artefactID, fileID string, start, length int64) (artefactport.VisitorFile, error) {
	caller, err := a.resolveVisitorFileCaller(ctx, rawAssetToken, artefactID)
	if err != nil {
		return artefactport.VisitorFile{}, err
	}
	return a.artefacts.OpenVisitorFileRange(ctx, artefactID, caller, fileID, start, length)
}
