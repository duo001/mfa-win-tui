package storage

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"mfa/internal/models"
)

func GetDbPath() string {
	if envPath := os.Getenv("MFA_DB_PATH"); envPath != "" {
		if fi, err := os.Stat(envPath); err == nil {
			if fi.IsDir() {
				fmt.Fprintf(os.Stderr, "Error: MFA_DB_PATH points to a directory, it must be a file path: %s\n", envPath)
				os.Exit(1)
			}
			return envPath
		}
		dir := filepath.Dir(envPath)
		if err := os.MkdirAll(dir, 0700); err != nil {
			fmt.Fprintf(os.Stderr, "Error: cannot create directory: %v\n", err)
			os.Exit(1)
		}
		return envPath
	}

	// Portable build: keep the encrypted database next to the executable when
	// its directory is writable, so the whole setup (mfa.exe + storage.db) can
	// be carried on a USB drive.
	if dir, ok := portableDir(); ok {
		return filepath.Join(dir, "storage.db")
	}

	baseConfigDir, err := os.UserConfigDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot find user config directory: %v\n", err)
		os.Exit(1)
	}
	appConfigDir := filepath.Join(baseConfigDir, "mfa")

	if err := os.MkdirAll(appConfigDir, 0700); err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot create storage directory: %v\n", err)
		os.Exit(1)
	}

	return filepath.Join(appConfigDir, "storage.db")
}

var (
	portableOnce sync.Once
	portablePath string
)

// portableDir returns the directory containing the running executable when it
// is writable, so the encrypted database can live right next to the binary.
// If the directory is read-only but already holds a storage.db, that directory
// is still used so read-only commands keep working.
func portableDir() (string, bool) {
	portableOnce.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		dir := filepath.Dir(exe)

		probe := filepath.Join(dir, fmt.Sprintf(".mfa-write-test-%d", os.Getpid()))
		f, err := os.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			f.Close()
			os.Remove(probe)
			portablePath = dir
			return
		}

		if fi, statErr := os.Stat(filepath.Join(dir, "storage.db")); statErr == nil && !fi.IsDir() {
			portablePath = dir
		}
	})
	return portablePath, portablePath != ""
}

// DatabaseExists reports whether the encrypted database file already exists.
func DatabaseExists() bool {
	fi, err := os.Stat(GetDbPath())
	return err == nil && !fi.IsDir()
}

// loadStore is the CLI-facing loader: it exits on an unreadable database.
func loadStore() models.Storage {
	s, err := loadStoreSafe()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading database: %v\n", err)
		os.Exit(1)
	}
	return s
}

// loadStoreSafe reads the database file. A missing file yields a fresh store
// with a new random salt; nothing is written until saveStore is called.
func loadStoreSafe() (models.Storage, error) {
	s := models.Storage{Accounts: []string{}}
	data, err := os.ReadFile(GetDbPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			salt, err := generateSalt(32)
			if err != nil {
				return s, err
			}
			s.Salt = salt
			return s, nil
		}
		return s, fmt.Errorf("read database: %w", err)
	}

	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&s); err != nil {
		return s, fmt.Errorf("decode database: %w", err)
	}
	if s.Accounts == nil {
		s.Accounts = []string{}
	}
	return s, nil
}

// InitStore creates a new encrypted database protected by password. It never
// overwrites an existing database.
func InitStore(password string) error {
	if strings.TrimSpace(password) == "" {
		return errors.New("master password must not be empty")
	}
	if DatabaseExists() {
		return errors.New("database already exists")
	}
	s, err := loadStoreSafe()
	if err != nil {
		return err
	}
	return saveStore(s, make(models.AccountsDecode), password)
}

// AccountsAll decrypts and returns every account in the database.
func AccountsAll(password string) (models.AccountsDecode, error) {
	s, err := loadStoreSafe()
	if err != nil {
		return nil, err
	}
	return decode(s.Data, password, s.Salt)
}

func saveStore(s models.Storage, accounts models.AccountsDecode, password string) error {
	data, err := encode(accounts, password, s.Salt)
	if err != nil {
		return err
	}

	s.Data = data
	s.Accounts = slices.Collect(maps.Keys(accounts))
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(s); err != nil {
		return err
	}

	if err := os.WriteFile(GetDbPath(), buf.Bytes(), 0600); err != nil {
		return err
	}

	return nil
}
