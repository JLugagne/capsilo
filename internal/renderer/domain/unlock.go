package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"math"
	"time"
)

// PublicUnlockCookie remembers, on the app host only, that this browser entered the
// password of one public link. It is HttpOnly, Secure, SameSite=Strict, host-only and
// scoped to UnlockCookiePath: only the public-link exchange ever receives it.
const PublicUnlockCookie = "__Secure-capsilo_unlock"

// PublicUnlockMaxAge bounds how long a browser stays unlocked; the public link's own
// expiry shortens it.
const PublicUnlockMaxAge = 7 * 24 * time.Hour

const (
	unlockKeyLabel    = "capsilo-public-unlock-v1"
	unlockTagLabel    = "capsilo-public-unlock-tag\x00"
	unlockFPLabel     = "capsilo-public-unlock-fingerprint\x00"
	unlockVersion     = byte(1)
	unlockIDLen       = 36
	unlockPayloadLen  = 1 + unlockIDLen + 8 + sha256.Size
	unlockRawLen      = unlockPayloadLen + sha256.Size
	maxUnlockTokenLen = 256
)

// UnlockCookiePath is the only path the unlock cookie of artefactID (canonical
// lowercase UUID) is sent to.
func UnlockCookiePath(artefactID string) string {
	return "/_r/" + artefactID + "/_auth/exchange"
}

// PublicUnlock is a freshly signed unlock token to set in PublicUnlockCookie for MaxAge
// (whole seconds, at least one). The zero value means no cookie.
type PublicUnlock struct {
	Token  string
	MaxAge time.Duration
}

// UnlockKeys signs and verifies the stateless unlock tokens of public link passwords:
// version, artefact id, expiry and a keyed fingerprint of the current password binding,
// under an HMAC-SHA256 tag. A token never holds the password or its hash, and stops
// verifying once the password changes or is removed. The zero value is disabled: Sign
// returns "" and Open always fails. Safe for concurrent use.
type UnlockKeys struct {
	key []byte
}

// NewUnlockKeys derives the unlock key from the instance master key (security.master_key,
// shared by the backend and frontend pods) with its own domain-separation label. An
// empty master key gives disabled keys.
func NewUnlockKeys(masterKey []byte) UnlockKeys {
	if len(masterKey) == 0 {
		return UnlockKeys{}
	}
	mac := hmac.New(sha256.New, masterKey)
	mac.Write([]byte(unlockKeyLabel))
	return UnlockKeys{key: mac.Sum(nil)}
}

// Enabled reports whether tokens can be signed and verified.
func (k UnlockKeys) Enabled() bool { return len(k.key) > 0 }

// UnlockToken is an unlock token whose tag, version, artefact and expiry are verified;
// Binds still has to check it against the current password binding.
type UnlockToken struct {
	artefactID  string
	fingerprint []byte
	Expires     time.Time
}

// Sign returns the unlock token of artefactID (canonical lowercase UUID) for the
// password binding, valid until expires. It returns "" when the keys are disabled, the
// binding is empty or the id is not canonical.
func (k UnlockKeys) Sign(artefactID, binding string, expires time.Time) string {
	exp := expires.Unix()
	if !k.Enabled() || binding == "" || len(artefactID) != unlockIDLen || exp <= 0 {
		return ""
	}
	if id, ok := ParseArtefactID(artefactID); !ok || id != artefactID {
		return ""
	}
	buf := make([]byte, 0, unlockRawLen)
	buf = append(buf, unlockVersion)
	buf = append(buf, artefactID...)
	buf = binary.BigEndian.AppendUint64(buf, uint64(exp))
	buf = append(buf, k.fingerprint(artefactID, binding)...)
	buf = append(buf, k.tag(buf)...)
	return base64.RawURLEncoding.EncodeToString(buf)
}

// Open verifies the tag, version, artefact and expiry of raw (constant-time comparisons).
// It reports false for anything malformed, tampered, signed with another key, bound to
// another artefact or expired at now.
func (k UnlockKeys) Open(raw, artefactID string, now time.Time) (UnlockToken, bool) {
	if !k.Enabled() || raw == "" || len(raw) > maxUnlockTokenLen || len(artefactID) != unlockIDLen {
		return UnlockToken{}, false
	}
	buf, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || len(buf) != unlockRawLen {
		return UnlockToken{}, false
	}
	payload, tag := buf[:unlockPayloadLen], buf[unlockPayloadLen:]
	if !hmac.Equal(tag, k.tag(payload)) {
		return UnlockToken{}, false
	}
	if payload[0] != unlockVersion || subtle.ConstantTimeCompare(payload[1:1+unlockIDLen], []byte(artefactID)) != 1 {
		return UnlockToken{}, false
	}
	stamp := binary.BigEndian.Uint64(payload[1+unlockIDLen : 1+unlockIDLen+8])
	if stamp > math.MaxInt64 {
		return UnlockToken{}, false
	}
	exp := time.Unix(int64(stamp), 0)
	if !now.Before(exp) {
		return UnlockToken{}, false
	}
	return UnlockToken{artefactID: artefactID, fingerprint: payload[1+unlockIDLen+8:], Expires: exp}, true
}

// Binds reports whether an opened token was signed for this exact password binding
// (constant-time); an empty binding (no password any more) never matches.
func (k UnlockKeys) Binds(t UnlockToken, binding string) bool {
	if !k.Enabled() || binding == "" || t.artefactID == "" {
		return false
	}
	return hmac.Equal(t.fingerprint, k.fingerprint(t.artefactID, binding))
}

func (k UnlockKeys) fingerprint(artefactID, binding string) []byte {
	mac := hmac.New(sha256.New, k.key)
	mac.Write([]byte(unlockFPLabel))
	mac.Write([]byte(artefactID))
	mac.Write([]byte{0})
	mac.Write([]byte(binding))
	return mac.Sum(nil)
}

func (k UnlockKeys) tag(payload []byte) []byte {
	mac := hmac.New(sha256.New, k.key)
	mac.Write([]byte(unlockTagLabel))
	mac.Write(payload)
	return mac.Sum(nil)
}
