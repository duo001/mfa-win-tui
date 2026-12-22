package storage

import (
	"bytes"
	"encoding/base32"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"mfa/internal/gamigration"
	"mfa/internal/models"
	"mfa/internal/qrdecode"
	"mfa/internal/totp"
)

func AccountList() []string {
	s := loadStore()
	return s.Accounts
}

func AccountGet(label, password string) (models.Account, error) {
	accounts, err := AccountsAll(password)
	if err != nil {
		return models.Account{}, err
	}

	account, ok := accounts[label]
	if !ok {
		return models.Account{}, fmt.Errorf("'%s' does not exist", label)
	}

	return account, nil
}

func AccountAdd(label, password string, account models.Account) error {
	s, err := loadStoreSafe()
	if err != nil {
		return err
	}
	accounts, err := decode(s.Data, password, s.Salt)
	if err != nil {
		return err
	}

	_, ok := accounts[label]
	if ok {
		return fmt.Errorf("'%s' label exists", label)
	}

	if !totp.ValidSecret(account.Secret) {
		return fmt.Errorf("2fa code not valid")
	}

	accounts[label] = account
	return saveStore(s, accounts, password)
}

func AccountRename(label, newLabel, password string) error {
	s, err := loadStoreSafe()
	if err != nil {
		return err
	}
	accounts, err := decode(s.Data, password, s.Salt)
	if err != nil {
		return err
	}

	account, ok := accounts[label]
	if !ok {
		return fmt.Errorf("'%s' does not exist", label)
	}

	if _, exists := accounts[newLabel]; exists {
		return fmt.Errorf("'%s' already exists", newLabel)
	}

	accounts[newLabel] = account
	delete(accounts, label)
	return saveStore(s, accounts, password)
}

func AccountDelete(label, password string) error {
	s, err := loadStoreSafe()
	if err != nil {
		return err
	}
	accounts, err := decode(s.Data, password, s.Salt)
	if err != nil {
		return err
	}

	_, ok := accounts[label]
	if !ok {
		return fmt.Errorf("'%s' does not exist", label)
	}

	delete(accounts, label)
	return saveStore(s, accounts, password)
}

func AccountGenCode(label, password string) (string, string, int, error) {
	account, err := AccountGet(label, password)

	if err != nil {
		return "", "", 0, err
	}

	code, nextCode, timeLeft := totp.GenerateCode(account)
	return code, nextCode, timeLeft, nil
}

func AccountGenURI(label, password string) (string, error) {
	account, err := AccountGet(label, password)

	if err != nil {
		return "", err
	}

	return totp.UriGen(label, account) + "\n", nil
}

// ImportReport describes the outcome of an import: the labels that were added
// and human readable notes about entries that were skipped or renamed.
type ImportReport struct {
	Imported []string
	Messages []string
}

func (r *ImportReport) logf(format string, args ...any) {
	r.Messages = append(r.Messages, fmt.Sprintf(format, args...))
}

// AccountImport imports accounts from:
//   - a plain text file with one otpauth:// or otpauth-migration:// URI per line
//   - a QR code image (PNG/JPEG/GIF) produced by Google Authenticator's
//     "Transfer accounts" screen
//   - an otpauth:// or otpauth-migration:// URI passed directly as the argument
//
// Notes about skipped or renamed entries are printed to stderr. Use
// AccountImportReport to receive them programmatically (e.g. from the TUI).
func AccountImport(path, password string) ([]string, error) {
	report, err := AccountImportReport(path, password)
	for _, msg := range report.Messages {
		fmt.Fprintln(os.Stderr, msg)
	}
	return report.Imported, err
}

// AccountImportReport is AccountImport without printing to stderr.
func AccountImportReport(path, password string) (ImportReport, error) {
	report := ImportReport{Imported: []string{}}
	s, err := loadStoreSafe()
	if err != nil {
		return report, err
	}
	accounts, err := decode(s.Data, password, s.Salt)
	if err != nil {
		return report, err
	}

	lines, err := readImportSource(path)
	if err != nil {
		return report, err
	}

	for _, line := range lines {
		switch {
		case strings.HasPrefix(strings.ToLower(line), "otpauth-migration://"):
			added, err := importGoogleMigration(line, accounts, &report)
			if err != nil {
				report.logf("Warning: skip invalid migration URI: %v", err)
				continue
			}
			report.Imported = append(report.Imported, added...)
		case strings.HasPrefix(strings.ToLower(line), "otpauth://"):
			if label, ok := importOTPAuthURI(line, accounts, &report); ok {
				report.Imported = append(report.Imported, label)
			}
		}
	}

	if err := saveStore(s, accounts, password); err != nil {
		return report, err
	}
	return report, nil
}

// readImportSource returns the candidate URI lines from a file, an image or a
// direct URI argument.
func readImportSource(source string) ([]string, error) {
	trimmed := strings.TrimSpace(source)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "otpauth-migration://") || strings.HasPrefix(lower, "otpauth://") {
		return []string{trimmed}, nil
	}

	data, err := os.ReadFile(trimmed)
	if err != nil {
		return nil, fmt.Errorf("Error open file %v\n", err)
	}

	if isImageData(data) {
		text, err := qrdecode.DecodeFile(trimmed)
		if err != nil {
			return nil, err
		}
		return splitImportLines(text), nil
	}
	return splitImportLines(string(data)), nil
}

func isImageData(data []byte) bool {
	return bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) ||
		bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) ||
		bytes.HasPrefix(data, []byte("GIF87a")) ||
		bytes.HasPrefix(data, []byte("GIF89a"))
}

func splitImportLines(text string) []string {
	text = strings.TrimPrefix(text, "\ufeff")
	raw := strings.Split(text, "\n")
	lines := make([]string, 0, len(raw))
	for _, l := range raw {
		l = strings.TrimSpace(strings.TrimPrefix(l, "\ufeff"))
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// importOTPAuthURI imports a single standard otpauth://totp URI, such as the
// lines produced by Aegis Authenticator's "Export -> Plain text" option.
//
// The full label ("Issuer:account") is kept as-is. If a label is already used
// by a different account a numeric suffix is appended, so several accounts
// from the same issuer do not collide (the upstream implementation truncated
// labels at the colon and skipped such accounts).
func importOTPAuthURI(line string, accounts models.AccountsDecode, report *ImportReport) (string, bool) {
	u, err := url.Parse(line)
	if err != nil {
		return "", false
	}

	kind := strings.ToLower(u.Host)
	if kind != "totp" {
		report.logf("Skip: unsupported OTP type '%s': %s", kind, shorten(line))
		return "", false
	}

	q := u.Query()
	label := strings.TrimSpace(strings.TrimPrefix(u.Path, "/"))
	if label == "" {
		label = strings.TrimSpace(q.Get("issuer"))
	}
	if label == "" {
		return "", false
	}

	secret := strings.TrimSpace(q.Get("secret"))
	if secret == "" {
		return "", false
	}

	digits, _ := strconv.Atoi(q.Get("digits"))
	period, _ := strconv.Atoi(q.Get("period"))
	algo := q.Get("algorithm")

	account := models.NewAccount(secret, digits, period, algo)
	if !totp.ValidSecret(account.Secret) {
		report.logf("Skip: '%s' has an invalid secret", label)
		return "", false
	}

	uniqueLabel, ok := claimImportLabel(label, account, accounts, report)
	if !ok {
		return "", false
	}
	accounts[uniqueLabel] = account
	return uniqueLabel, true
}

// importGoogleMigration imports all TOTP entries of a decoded Google
// Authenticator migration payload into accounts.
func importGoogleMigration(uri string, accounts models.AccountsDecode, report *ImportReport) ([]string, error) {
	payload, err := gamigration.DecodeURI(uri)
	if err != nil {
		return nil, err
	}

	imported := []string{}
	for i, p := range payload.Params {
		label := p.Label()
		if label == "" {
			label = fmt.Sprintf("account-%d", i+1)
		}

		if p.IsHOTP() {
			report.logf("Skip: '%s' is a counter-based HOTP account, which mfa does not support", label)
			continue
		}
		if p.Type != 0 && p.Type != gamigration.TypeTOTP {
			report.logf("Skip: '%s' has unsupported OTP type %d", label, p.Type)
			continue
		}
		algo := p.AlgorithmName()
		if algo == "" {
			report.logf("Skip: '%s' uses unsupported algorithm %d", label, p.Algorithm)
			continue
		}
		if len(p.Secret) == 0 {
			report.logf("Skip: '%s' has an empty secret", label)
			continue
		}

		secret := base32.StdEncoding.EncodeToString(p.Secret)
		if !totp.ValidSecret(secret) {
			report.logf("Skip: '%s' has an invalid secret", label)
			continue
		}

		// Google Authenticator's migration payload has no period field; TOTP
		// entries always use 30 seconds.
		account := models.NewAccount(secret, p.DigitCount(), 30, algo)

		uniqueLabel, ok := claimImportLabel(label, account, accounts, report)
		if !ok {
			continue
		}
		accounts[uniqueLabel] = account
		imported = append(imported, uniqueLabel)
	}
	return imported, nil
}

// claimImportLabel picks a free label for account. If the label already holds
// the same account it is treated as a repeat import and skipped; if it holds a
// different account a numeric suffix is appended so no token is lost.
func claimImportLabel(label string, account models.Account, accounts models.AccountsDecode, report *ImportReport) (string, bool) {
	// Compare secrets without padding/case differences: Google's export always
	// pads base32, while Aegis and others may omit the trailing '='.
	normalizeSecret := func(s string) string {
		return strings.ToUpper(strings.TrimRight(strings.TrimSpace(s), "="))
	}
	sameAccount := func(a models.Account) bool {
		return normalizeSecret(a.Secret) == normalizeSecret(account.Secret) &&
			a.Digits == account.Digits &&
			a.Period == account.Period &&
			strings.EqualFold(a.Algorithm, account.Algorithm)
	}

	if existing, exists := accounts[label]; !exists {
		return label, true
	} else if sameAccount(existing) {
		report.logf("Skip: account '%s' already exists", label)
		return "", false
	}

	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s (%d)", label, n)
		existing, exists := accounts[candidate]
		if !exists {
			report.logf("Warning: label '%s' already exists, importing as '%s'", label, candidate)
			return candidate, true
		}
		if sameAccount(existing) {
			report.logf("Skip: account '%s' already exists as '%s'", label, candidate)
			return "", false
		}
	}
}

func shorten(s string) string {
	const max = 48
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func AccountExport(path, password string) error {
	s, err := loadStoreSafe()
	if err != nil {
		return err
	}
	accounts, err := decode(s.Data, password, s.Salt)
	if err != nil {
		return err
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("failed to open file for export: %v", err)
	}
	defer file.Close()

	for label, account := range accounts {
		uri := totp.UriGen(label, account)
		file.WriteString(uri + "\n")
	}

	return nil
}
