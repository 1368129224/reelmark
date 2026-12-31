// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	memory     = 64 * 1024
	iterations = 3
	parallel   = 2
	keyLen     = 32
)

func HashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", errors.New("密码长度至少为 8 位")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, iterations, memory, parallel, keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, iterations, parallel,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) != keyLen || m > 256*1024 || t > 10 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

type Authenticator struct {
	mu     sync.Mutex
	secret []byte
	login  map[string][]time.Time
}

func New(path string) (*Authenticator, error) {
	secret := make([]byte, 32)
	if b, err := readFile(path); err == nil && len(b) >= 32 {
		return &Authenticator{secret: b[:32], login: map[string][]time.Time{}}, nil
	}
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	if err := writeSecret(path, secret); err != nil {
		return nil, err
	}
	return &Authenticator{secret: secret, login: map[string][]time.Time{}}, nil
}

func (a *Authenticator) Allow(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	list := a.login[ip]
	kept := list[:0]
	for _, t := range list {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	a.login[ip] = kept
	return len(kept) < 5
}

func (a *Authenticator) Fail(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.login[ip] = append(a.login[ip], time.Now())
}

func (a *Authenticator) Success(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.login, ip)
}

// Issue returns a signed session token bound to the current password hash.
func (a *Authenticator) Issue(username, passwordHash string, ttl time.Duration) string {
	tok, _ := a.IssueWithExpiry(username, passwordHash, ttl)
	return tok
}

// IssueWithExpiry returns a signed token and its unix expiration timestamp (seconds).
func (a *Authenticator) IssueWithExpiry(username, passwordHash string, ttl time.Duration) (string, int64) {
	exp := time.Now().Add(ttl).Unix()
	body := base64.RawURLEncoding.EncodeToString([]byte(username + "\n" + fingerprint(passwordHash) + "\n" + strconv.FormatInt(exp, 10)))
	sig := a.sign(body)
	return body + "." + sig, exp
}

func (a *Authenticator) Verify(token, username, passwordHash string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 2 || !hmac.Equal([]byte(a.sign(parts[0])), []byte(parts[1])) {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	fields := strings.Split(string(raw), "\n")
	if len(fields) != 3 || subtle.ConstantTimeCompare([]byte(fields[0]), []byte(username)) != 1 || subtle.ConstantTimeCompare([]byte(fields[1]), []byte(fingerprint(passwordHash))) != 1 {
		return false
	}
	exp, err := strconv.ParseInt(fields[2], 10, 64)
	return err == nil && time.Now().Unix() < exp
}

func (a *Authenticator) sign(s string) string {
	m := hmac.New(sha256.New, a.secret)
	_, _ = m.Write([]byte(s))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func fingerprint(s string) string {
	sum := sha256.Sum256([]byte(s))
	return base64.RawStdEncoding.EncodeToString(sum[:])
}
