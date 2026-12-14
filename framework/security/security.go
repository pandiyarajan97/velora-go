package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"velora-go/framework/database"
)

// HashManager hashes and verifies passwords using salted iterated HMAC-SHA256 (PBKDF2-style).
type HashManager struct{}

const pbkdf2Iterations = 12000

// Make hashes a plaintext password with a random 16-byte salt.
func (HashManager) Make(plain string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	dk := pbkdf2SHA256([]byte(plain), salt, pbkdf2Iterations, 32)
	return fmt.Sprintf("pbkdf2$%d$%s$%s", pbkdf2Iterations, hex.EncodeToString(salt), hex.EncodeToString(dk))
}

// Check verifies a plaintext password against a stored hash.
func (HashManager) Check(plain, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(parts[3])
	if err != nil {
		return false
	}
	dk := pbkdf2SHA256([]byte(plain), salt, pbkdf2Iterations, len(expected))
	return hmac.Equal(dk, expected)
}

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := func(key, data []byte) []byte {
		mac := hmac.New(sha256.New, key)
		mac.Write(data)
		return mac.Sum(nil)
	}
	numBlocks := (keyLen + 31) / 32
	var dk []byte
	for block := 1; block <= numBlocks; block++ {
		u := make([]byte, len(salt)+4)
		copy(u, salt)
		u[len(salt)] = byte(block >> 24)
		u[len(salt)+1] = byte(block >> 16)
		u[len(salt)+2] = byte(block >> 8)
		u[len(salt)+3] = byte(block)
		u = prf(password, u)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 2; i <= iter; i++ {
			u = prf(password, u)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

// Encrypter provides AES-256-GCM authenticated encryption.
type Encrypter struct {
	key []byte
}

// NewEncrypter creates an Encrypter from a raw or "base64:"-prefixed key.
func NewEncrypter(rawKey string) *Encrypter {
	k := strings.TrimPrefix(rawKey, "base64:")
	decoded, err := base64.StdEncoding.DecodeString(k)
	var finalKey []byte
	if err == nil && len(decoded) == 32 {
		finalKey = decoded
	} else {
		sum := sha256.Sum256([]byte(rawKey))
		finalKey = sum[:]
	}
	return &Encrypter{key: finalKey}
}

// Encrypt encrypts plaintext into a base64 payload containing nonce + ciphertext.
func (e *Encrypter) Encrypt(plaintext string) (string, error) {
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decrypts a base64 AES-256-GCM payload.
func (e *Encrypter) Decrypt(payload string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("encrypter: invalid payload")
	}
	nonce, cipherBytes := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, cipherBytes, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// PolicyFunc authorizes a user for an action on a target resource.
type PolicyFunc func(user database.Row, target any) bool

// Gate manages authorization abilities and model policies.
type Gate struct {
	mu        sync.RWMutex
	abilities map[string]PolicyFunc
	policies  map[string]map[string]PolicyFunc
}

// NewGate initializes an authorization Gate.
func NewGate() *Gate {
	return &Gate{
		abilities: map[string]PolicyFunc{},
		policies:  map[string]map[string]PolicyFunc{},
	}
}

// Define registers a named Gate ability.
func (g *Gate) Define(ability string, fn PolicyFunc) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.abilities[ability] = fn
}

// Policy registers ability handlers for a resource type name (e.g., "post").
func (g *Gate) Policy(resource string, handlers map[string]PolicyFunc) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.policies[resource] = handlers
}

// Allows checks whether the user is authorized for ability on optional (resourceName, target).
func (g *Gate) Allows(user database.Row, ability string, resourceName string, target any) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if resourceName != "" {
		if handlers, ok := g.policies[resourceName]; ok {
			if fn, exists := handlers[ability]; exists {
				return fn(user, target)
			}
		}
	}
	if fn, ok := g.abilities[ability]; ok {
		return fn(user, target)
	}
	return false
}

// AuthManager issues and verifies Sanctum-style Personal Access Tokens and HS256 JWTs.
type AuthManager struct {
	dm     *database.DatabaseManager
	hash   HashManager
	secret []byte
}

// NewAuthManager constructs an AuthManager.
func NewAuthManager(dm *database.DatabaseManager, appKey string) *AuthManager {
	sum := sha256.Sum256([]byte(appKey))
	return &AuthManager{dm: dm, secret: sum[:]}
}

// Attempt validates email and password against the users table and returns the user row if valid.
func (a *AuthManager) Attempt(email, password string) (database.Row, bool) {
	user, err := a.dm.Table("users").Where("email", email).First()
	if err != nil || user == nil {
		return nil, false
	}
	if !a.hash.Check(password, fmt.Sprint(user["password"])) {
		return nil, false
	}
	return user, true
}

// IssueToken creates a Sanctum-style Personal Access Token stored hashed in personal_access_tokens.
func (a *AuthManager) IssueToken(user database.Row, name string) (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	plain := hex.EncodeToString(raw)
	sum := sha256.Sum256([]byte(plain))
	tokenHash := hex.EncodeToString(sum[:])

	rec, err := a.dm.Table("personal_access_tokens").Insert(database.Row{
		"user_id":    user["id"],
		"name":       name,
		"token":      tokenHash,
		"abilities":  `["*"]`,
		"created_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%v|%s", rec["id"], plain), nil
}

// VerifyToken resolves the authenticated user from a Sanctum token ("id|plain") or HS256 JWT.
func (a *AuthManager) VerifyToken(bearer string) (database.Row, error) {
	bearer = strings.TrimSpace(strings.TrimPrefix(bearer, "Bearer "))
	if bearer == "" {
		return nil, errors.New("auth: missing token")
	}
	if strings.Contains(bearer, "|") {
		parts := strings.SplitN(bearer, "|", 2)
		sum := sha256.Sum256([]byte(parts[1]))
		tokenHash := hex.EncodeToString(sum[:])
		pat, err := a.dm.Table("personal_access_tokens").
			Where("id", parts[0]).
			Where("token", tokenHash).
			First()
		if err != nil || pat == nil {
			return nil, errors.New("auth: invalid token")
		}
		user, err := a.dm.Table("users").Where("id", pat["user_id"]).First()
		if err != nil || user == nil {
			return nil, errors.New("auth: user not found")
		}
		return user, nil
	}
	// HS256 JWT fallback
	claims, err := a.VerifyJWT(bearer)
	if err != nil {
		return nil, err
	}
	user, err := a.dm.Table("users").Where("id", claims["sub"]).First()
	if err != nil || user == nil {
		return nil, errors.New("auth: user not found")
	}
	return user, nil
}

// RevokeToken deletes a Sanctum token.
func (a *AuthManager) RevokeToken(bearer string) error {
	bearer = strings.TrimSpace(strings.TrimPrefix(bearer, "Bearer "))
	if !strings.Contains(bearer, "|") {
		return nil
	}
	parts := strings.SplitN(bearer, "|", 2)
	_, err := a.dm.Table("personal_access_tokens").Where("id", parts[0]).Delete()
	return err
}

// IssueJWT signs an HS256 JWT token for a user.
func (a *AuthManager) IssueJWT(user database.Row, ttl time.Duration) (string, error) {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claims := map[string]any{
		"sub": user["id"],
		"exp": time.Now().Add(ttl).Unix(),
	}
	cb, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(cb)
	unsigned := hdr + "." + payload
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(unsigned))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return unsigned + "." + sig, nil
}

// VerifyJWT verifies an HS256 JWT token and returns claims.
func (a *AuthManager) VerifyJWT(token string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("jwt: malformed token")
	}
	unsigned := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(unsigned))
	expected := mac.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(got, expected) {
		return nil, errors.New("jwt: invalid signature")
	}
	rawClaims, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := json.Unmarshal(rawClaims, &claims); err != nil {
		return nil, err
	}
	if exp, ok := claims["exp"].(float64); ok && int64(exp) < time.Now().Unix() {
		return nil, errors.New("jwt: token expired")
	}
	return claims, nil
}
