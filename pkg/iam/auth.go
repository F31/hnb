package iam

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory  = 64 * 1024
	argonTime    = 3
	argonThreads = 2
	argonKeyLen  = 32
)

type PasswordHasher struct{}

func NewPasswordHasher() *PasswordHasher {
	return &PasswordHasher{}
}

func (ph *PasswordHasher) Hash(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

func (ph *PasswordHasher) Verify(password, hash string) bool {
	if strings.HasPrefix(hash, "argon2id$") {
		return verifyArgon2(password, hash)
	}
	return verifyLegacySHA256(password, hash)
}

func verifyArgon2(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != "argon2id" || parts[1] != "v=19" {
		return false
	}
	var memory uint32
	var iterations uint32
	var threads uint8
	for _, setting := range strings.Split(parts[2], ",") {
		key, value, ok := strings.Cut(setting, "=")
		if !ok {
			return false
		}
		parsed, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return false
		}
		switch key {
		case "m":
			memory = uint32(parsed)
		case "t":
			iterations = uint32(parsed)
		case "p":
			threads = uint8(parsed)
		default:
			return false
		}
	}
	if memory == 0 || iterations == 0 || threads == 0 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	computed := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(expected)))
	return hmacEqual(computed, expected)
}

func verifyLegacySHA256(password, hash string) bool {
	parts := strings.SplitN(hash, ":", 2)
	if len(parts) != 2 {
		return false
	}
	salt, err := hex.DecodeString(parts[0])
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	computed := sha256.Sum256(append(bytes.Clone(salt), []byte(password)...))
	return hmacEqual(computed[:], expected)
}

type Authenticator struct {
	hasher    *PasswordHasher
	userStore UserStore
}

type UserStore interface {
	GetByUsername(username string) (*User, error)
	GetByID(id string) (*User, error)
	CreateUser(user *User) error
	UpdateUser(user *User) error
	DeleteUser(id string) error
	ListUsers() ([]User, error)
}

func NewAuthenticator(userStore UserStore) *Authenticator {
	return &Authenticator{
		hasher:    NewPasswordHasher(),
		userStore: userStore,
	}
}

func (a *Authenticator) Authenticate(username, password string) (*User, error) {
	user, err := a.userStore.GetByUsername(username)
	if err != nil {
		return nil, fmt.Errorf("user not found")
	}
	if !user.IsActive {
		return nil, fmt.Errorf("user is disabled")
	}
	if !a.hasher.Verify(password, user.PasswordHash) {
		return nil, fmt.Errorf("invalid password")
	}
	return user, nil
}

func (a *Authenticator) NewPasswordHash(password string) (string, error) {
	return a.hasher.Hash(password)
}

func (a *Authenticator) CreateUser(username, password, email, phone, displayName string) (*User, error) {
	hash, err := a.hasher.Hash(password)
	if err != nil {
		return nil, err
	}

	user := &User{
		ID:           generateID(),
		Username:     username,
		Email:        email,
		Phone:        phone,
		DisplayName:  displayName,
		PasswordHash: hash,
		Source:       "local",
		IsActive:     true,
	}

	if err := a.userStore.CreateUser(user); err != nil {
		return nil, err
	}
	return user, nil
}

func hmacEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	result := 0
	for i := range a {
		result |= int(a[i]) ^ int(b[i])
	}
	return result == 0
}

func init() {
	_ = rand.Reader
}
