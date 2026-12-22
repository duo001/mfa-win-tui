package tui

import (
	"bytes"
	"io"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mfa/internal/storage"
)

// chunkReader returns one pre-defined chunk per Read call, which makes Bubble
// Tea parse every chunk as a separate key event.
type chunkReader struct {
	chunks []string
}

func (r *chunkReader) Read(p []byte) (int, error) {
	if len(r.chunks) == 0 {
		return 0, io.EOF
	}
	chunk := r.chunks[0]
	r.chunks = r.chunks[1:]
	return copy(p, chunk), nil
}

func TestProgramSmoke(t *testing.T) {
	t.Setenv("MFA_DB_PATH", filepath.Join(t.TempDir(), "storage.db"))
	m := newModel()

	in := &chunkReader{chunks: []string{
		"pw123", "\r", // master password, next -> confirm
		"pw123", "\r", // confirm, create vault
		"a",    // open add form
		"Demo", // label
		"\t",   // next field (secret)
		"JBSWY3DPEHPK3PXP",
		"\r", // save
		"q",  // quit
	}}
	var out bytes.Buffer
	p := tea.NewProgram(m, tea.WithInput(in), tea.WithOutput(&out))

	if _, err := p.Run(); err != nil {
		t.Fatalf("program run error: %v", err)
	}
	if !storage.DatabaseExists() {
		t.Fatalf("database not created by program")
	}
	accounts, err := storage.AccountsAll("pw123")
	if err != nil {
		t.Fatalf("AccountsAll: %v", err)
	}
	if _, ok := accounts["Demo"]; !ok {
		t.Fatalf("expected Demo account, got %v", accounts)
	}
}
