package samladapter

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/crewjam/saml"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrSAMLRequestNotFound is returned when a RelayState token is unknown, expired, or already consumed.
var ErrSAMLRequestNotFound = errors.New("samladapter: unknown or expired authn request")

// StateStore persists single-use SAML AuthnRequest IDs (for InResponseTo validation)
// and consumed SAML Assertion IDs (to prevent assertion replay across pods).
type StateStore interface {
	saml.AssertionReplayCache
	SaveRequest(ctx context.Context, relayTokenHash, requestID, nextURL string, expiresAt time.Time) error
	ConsumeRequest(ctx context.Context, relayTokenHash string, now time.Time) (requestID, nextURL string, err error)
}

const pgReplayOpTimeout = 5 * time.Second

type pgStateStore struct {
	pool *pgxpool.Pool
}

// NewPGStateStore returns a PostgreSQL-backed SAML request & replay store shared across backend pods.
func NewPGStateStore(pool *pgxpool.Pool) StateStore {
	return &pgStateStore{pool: pool}
}

func (s *pgStateStore) SaveRequest(ctx context.Context, relayTokenHash, requestID, nextURL string, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO identity_saml_requests (relay_token_hash, request_id, next_url, expires_at)
		VALUES ($1, $2, $3, $4)`,
		relayTokenHash, requestID, nextURL, expiresAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("samladapter: save request: %w", err)
	}
	return nil
}

func (s *pgStateStore) ConsumeRequest(ctx context.Context, relayTokenHash string, now time.Time) (string, string, error) {
	var requestID, nextURL string
	err := s.pool.QueryRow(ctx, `
		DELETE FROM identity_saml_requests
		WHERE relay_token_hash = $1 AND expires_at > $2
		RETURNING request_id, next_url`,
		relayTokenHash, now.UTC(),
	).Scan(&requestID, &nextURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrSAMLRequestNotFound
	}
	if err != nil {
		return "", "", fmt.Errorf("samladapter: consume request: %w", err)
	}
	return requestID, nextURL, nil
}

func (s *pgStateStore) Consume(assertionID string, expiresAt time.Time) error {
	if assertionID == "" {
		return errors.New("samladapter: empty assertion id")
	}
	ctx, cancel := context.WithTimeout(context.Background(), pgReplayOpTimeout)
	defer cancel()

	// Remove this specific replay entry if it has already expired (PK lookup, O(1)).
	_, _ = s.pool.Exec(ctx, `DELETE FROM identity_saml_replays WHERE assertion_id = $1 AND expires_at <= NOW()`, assertionID)

	var inserted string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO identity_saml_replays (assertion_id, expires_at)
		VALUES ($1, $2)
		ON CONFLICT (assertion_id) DO NOTHING
		RETURNING assertion_id`,
		assertionID, expiresAt.UTC(),
	).Scan(&inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		return saml.ErrAssertionReplayed
	}
	if err != nil {
		return fmt.Errorf("samladapter: record assertion replay: %w", err)
	}
	return nil
}

type memRequest struct {
	requestID string
	nextURL   string
	expiresAt time.Time
}

type memStateStore struct {
	mu       sync.Mutex
	requests map[string]memRequest
	replays  map[string]time.Time
	now      func() time.Time
}

// NewMemoryStateStore returns a concurrency-safe in-memory StateStore (for unit tests).
func NewMemoryStateStore(now func() time.Time) StateStore {
	if now == nil {
		now = time.Now
	}
	return &memStateStore{
		requests: make(map[string]memRequest),
		replays:  make(map[string]time.Time),
		now:      now,
	}
}

func (m *memStateStore) SaveRequest(_ context.Context, relayTokenHash, requestID, nextURL string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	for k, v := range m.requests {
		if !v.expiresAt.After(now) {
			delete(m.requests, k)
		}
	}
	m.requests[relayTokenHash] = memRequest{requestID: requestID, nextURL: nextURL, expiresAt: expiresAt}
	return nil
}

func (m *memStateStore) ConsumeRequest(_ context.Context, relayTokenHash string, now time.Time) (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.requests[relayTokenHash]
	if !ok {
		return "", "", ErrSAMLRequestNotFound
	}
	delete(m.requests, relayTokenHash)
	if !rec.expiresAt.After(now) {
		return "", "", ErrSAMLRequestNotFound
	}
	return rec.requestID, rec.nextURL, nil
}

func (m *memStateStore) Consume(assertionID string, expiresAt time.Time) error {
	if assertionID == "" {
		return errors.New("samladapter: empty assertion id")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	for k, exp := range m.replays {
		if !exp.After(now) {
			delete(m.replays, k)
		}
	}
	if exp, exists := m.replays[assertionID]; exists && exp.After(now) {
		return saml.ErrAssertionReplayed
	}
	m.replays[assertionID] = expiresAt
	return nil
}
