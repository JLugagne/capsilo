package crypto

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters of new password hashes (OWASP minimum profile: 19 MiB, 2 passes,
// 1 lane). Stored hashes carry their own parameters, so these can be raised later.
const (
	argonTime      = 2
	argonMemoryKiB = 19 * 1024
	argonThreads   = 1
	argonKeyLen    = 32
	argonSaltLen   = 16

	maxArgonMemoryKiB = 256 * 1024
	maxArgonTime      = 10
	maxArgonThreads   = 8
)

// argonSlots bounds concurrent argon2id computations per process, so a burst of
// password attempts cannot exhaust the pod's memory.
var argonSlots = make(chan struct{}, 4)

// ErrInvalidPasswordHash reports a stored hash that is not a well-formed argon2id PHC
// string within the accepted parameter bounds.
var ErrInvalidPasswordHash = errors.New("crypto: invalid argon2id password hash")

// HashPassword returns an argon2id PHC string ($argon2id$v=19$m=..,t=..,p=..$salt$key)
// with a fresh random salt. It blocks while too many hashes are being computed and
// returns ctx.Err() when ctx ends first.
func HashPassword(ctx context.Context, password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", errors.Join(errors.New("crypto: password salt"), err)
	}
	key, err := argonKey(ctx, password, salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	if err != nil {
		return "", err
	}
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword reports whether password matches the argon2id PHC string encoded, in
// constant time. It returns ErrInvalidPasswordHash for malformed or out-of-bounds
// hashes and ctx.Err() when ctx ends while waiting for a computation slot.
func VerifyPassword(ctx context.Context, password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, ErrInvalidPasswordHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, ErrInvalidPasswordHash
	}
	var memory, passes uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &threads); err != nil {
		return false, ErrInvalidPasswordHash
	}
	if memory < 8*uint32(max(threads, 1)) || memory > maxArgonMemoryKiB || passes < 1 || passes > maxArgonTime || threads < 1 || threads > maxArgonThreads {
		return false, ErrInvalidPasswordHash
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return false, ErrInvalidPasswordHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 64 {
		return false, ErrInvalidPasswordHash
	}
	got, err := argonKey(ctx, password, salt, passes, memory, threads, uint32(len(want))) // #nosec G115 -- len bounded to 64 above
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func argonKey(ctx context.Context, password string, salt []byte, passes, memory uint32, threads uint8, keyLen uint32) ([]byte, error) {
	select {
	case argonSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-argonSlots }()
	return argon2.IDKey([]byte(password), salt, passes, memory, threads, keyLen), nil
}
