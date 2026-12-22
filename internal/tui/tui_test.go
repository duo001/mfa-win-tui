package tui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"

	"mfa/internal/storage"
	"mfa/internal/totp"
)

// TestRenderQRLinesScannable rebuilds a bitmap from the ANSI half-block output
// and verifies that a QR decoder reads back the original URI.
func TestPasteOnlyGoesToFocusedInput(t *testing.T) {
	t.Setenv("MFA_DB_PATH", filepath.Join(t.TempDir(), "storage.db"))
	if err := clipboard.WriteAll("pasted-secret"); err != nil {
		t.Skipf("clipboard unavailable: %v", err)
	}
	m := newModel()
	m = apply(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m = apply(t, m, special(tea.KeyTab)) // focus moves to the confirm field

	// deliver runs a command and feeds every resulting message back into the
	// model, unpacking batches the way the Bubble Tea runtime does.
	var deliver func(m model, cmd tea.Cmd) model
	deliver = func(m model, cmd tea.Cmd) model {
		if cmd == nil {
			return m
		}
		switch msg := cmd().(type) {
		case nil:
			return m
		case tea.BatchMsg:
			for _, c := range msg {
				m = deliver(m, c)
			}
			return m
		default:
			return apply(t, m, msg)
		}
	}

	next, cmd := m.Update(special(tea.KeyCtrlV))
	m = next.(model)
	m = deliver(m, cmd)

	if got := m.confirmInput.Value(); got != "pasted-secret" {
		t.Fatalf("focused confirm input = %q, want pasted text", got)
	}
	if got := m.passwordInput.Value(); got != "" {
		t.Fatalf("blurred password input unexpectedly received paste: %q", got)
	}
}

func TestRenderQRLinesScannable(t *testing.T) {
	const uri = "otpauth://totp/Google:alice@gmail.com?secret=JBSWY3DPEHPK3PXP&issuer=mfa&digits=6&period=30&algorithm=SHA1"
	lines := renderQRLines(uri, 4)
	if len(lines) == 0 {
		t.Fatal("renderQRLines returned no lines")
	}
	cellRE := regexp.MustCompile(`\x1b\[38;5;(\d+);48;5;(\d+)m▀`)
	first := cellRE.FindAllStringSubmatch(lines[0], -1)
	if len(first) == 0 {
		t.Fatalf("unexpected QR line format: %q", lines[0])
	}
	cols := len(first)
	rows := len(lines) * 2

	img := image.NewGray(image.Rect(0, 0, cols, rows))
	for y, line := range lines {
		cells := cellRE.FindAllStringSubmatch(line, -1)
		if len(cells) != cols {
			t.Fatalf("line %d has %d cells, want %d", y, len(cells), cols)
		}
		for x, c := range cells {
			fg, _ := strconv.Atoi(c[1])
			bg, _ := strconv.Atoi(c[2])
			top, bottom := uint8(255), uint8(255)
			if fg == 16 {
				top = 0
			}
			if bg == 16 {
				bottom = 0
			}
			img.SetGray(x, y*2, color.Gray{Y: top})
			if y*2+1 < rows {
				img.SetGray(x, y*2+1, color.Gray{Y: bottom})
			}
		}
	}

	const scale = 4
	scaled := image.NewGray(image.Rect(0, 0, cols*scale, rows*scale))
	for y := 0; y < rows*scale; y++ {
		for x := 0; x < cols*scale; x++ {
			scaled.SetGray(x, y, img.GrayAt(x/scale, y/scale))
		}
	}
	bmp, err := gozxing.NewBinaryBitmapFromImage(scaled)
	if err != nil {
		t.Fatalf("NewBinaryBitmapFromImage: %v", err)
	}
	result, err := qrcode.NewQRCodeReader().Decode(bmp, nil)
	if err != nil {
		t.Fatalf("QR decode failed: %v", err)
	}
	if got := result.GetText(); got != uri {
		t.Fatalf("decoded QR text = %q, want %q", got, uri)
	}
}

func runes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func special(k tea.KeyType) tea.KeyMsg {
	return tea.KeyMsg{Type: k}
}

func apply(t *testing.T, m model, msg tea.Msg) model {
	t.Helper()
	next, _ := m.Update(msg)
	mm, ok := next.(model)
	if !ok {
		t.Fatalf("Update returned %T, want model", next)
	}
	return mm
}

func typeText(t *testing.T, m model, s string) model {
	t.Helper()
	for _, r := range s {
		m = apply(t, m, runes(string(r)))
	}
	return m
}

// setupThroughUI walks through the first-run password setup flow.
func setupThroughUI(t *testing.T, pw string) model {
	t.Helper()
	m := newModel()
	m = apply(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.screen != screenSetup {
		t.Fatalf("fresh database should open setup screen, got %v", m.screen)
	}
	m = typeText(t, m, pw)
	m = apply(t, m, special(tea.KeyEnter))
	if m.setupField != 1 {
		t.Fatalf("after first Enter should focus confirm field")
	}
	m = typeText(t, m, pw)
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenMain {
		t.Fatalf("after setup should be on main screen, got %v (err=%q)", m.screen, m.authErr)
	}
	return m
}

func TestSetupUnlockAndAccountLifecycle(t *testing.T) {
	t.Setenv("MFA_DB_PATH", filepath.Join(t.TempDir(), "storage.db"))
	const pw = "S3cret-pass!"

	m := newModel()
	m = apply(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.screen != screenSetup {
		t.Fatalf("fresh database should open setup screen, got %v", m.screen)
	}
	if storage.DatabaseExists() {
		t.Fatalf("database should not exist before setup")
	}

	// Mismatched confirmation is rejected and keeps us on the setup screen.
	m = typeText(t, m, pw)
	m = apply(t, m, special(tea.KeyEnter))
	m = typeText(t, m, "wrong")
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenSetup || m.authErr == "" {
		t.Fatalf("mismatched password should be rejected, screen=%v err=%q", m.screen, m.authErr)
	}
	if !strings.Contains(m.View(), "两次输入的密码不一致") {
		t.Fatalf("setup view should show mismatch error")
	}

	// Re-enter the confirmation correctly.
	m = typeText(t, m, pw)
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenMain {
		t.Fatalf("setup should finish on main screen, got %v (err=%q)", m.screen, m.authErr)
	}
	if !storage.DatabaseExists() {
		t.Fatalf("database file was not created")
	}
	if !strings.Contains(m.View(), "暂无账号") {
		t.Fatalf("empty vault should render the empty-state hint")
	}

	// --- add account via the form (label, Tab, secret, Tab, digits toggle, Tab, Tab, algo toggle, Enter)
	m = apply(t, m, runes("a"))
	if m.screen != screenAdd {
		t.Fatalf("'a' should open add form, got %v", m.screen)
	}
	m = typeText(t, m, "GitHub:alice")
	m = apply(t, m, special(tea.KeyTab))
	m = typeText(t, m, "jbswy3dpehpk3pxp") // lowercase on purpose
	m = apply(t, m, special(tea.KeyTab))   // digits toggle
	m = apply(t, m, special(tea.KeyRight)) // 6 -> 8
	m = apply(t, m, special(tea.KeyTab))   // period input
	m = apply(t, m, special(tea.KeyTab))   // algorithm toggle
	m = apply(t, m, special(tea.KeyRight)) // SHA1 -> SHA256
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenMain {
		t.Fatalf("add should return to main, got %v (err=%q)", m.screen, m.addErr)
	}
	acc, ok := m.all[0].Account, len(m.all) == 1
	if !ok || m.all[0].Label != "GitHub:alice" {
		t.Fatalf("expected GitHub:alice to be added, got %+v", m.all)
	}
	if acc.Secret != "JBSWY3DPEHPK3PXP" || acc.Digits != 8 || acc.Period != 30 || acc.Algorithm != "SHA256" {
		t.Fatalf("unexpected account fields: %+v", acc)
	}
	code, _, _ := totp.GenerateCode(acc)
	if len(code) != 8 {
		t.Fatalf("8-digit account generated %q", code)
	}

	// Chinese label and secret with spaces.
	m = apply(t, m, runes("a"))
	m = typeText(t, m, "谷歌:张三")
	m = apply(t, m, special(tea.KeyTab))
	m = typeText(t, m, "gezd gnbv gy3t qojq")
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenMain || len(m.all) != 2 {
		t.Fatalf("second account not added: screen=%v accounts=%+v err=%q", m.screen, m.all, m.addErr)
	}
	var foundChinese bool
	for _, e := range m.all {
		if e.Label == "谷歌:张三" {
			foundChinese = true
			if e.Account.Secret != "GEZDGNBVGY3TQOJQ" || e.Account.Digits != 6 || e.Account.Period != 30 || e.Account.Algorithm != "SHA1" {
				t.Fatalf("unexpected chinese account fields: %+v", e.Account)
			}
		}
	}
	if !foundChinese {
		t.Fatalf("chinese label missing from %+v", m.all)
	}
	if m.cursor >= len(m.visible) || m.visible[m.cursor].Label != "谷歌:张三" {
		t.Fatalf("newly added account should be selected, cursor=%d visible=%+v", m.cursor, m.visible)
	}

	// Duplicate label is rejected inside the form.
	m = apply(t, m, runes("a"))
	m = typeText(t, m, "GitHub:alice")
	m = apply(t, m, special(tea.KeyTab))
	m = typeText(t, m, "JBSWY3DPEHPK3PXP")
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenAdd || !strings.Contains(m.addErr, "标签已存在") {
		t.Fatalf("duplicate label should be rejected, screen=%v err=%q", m.screen, m.addErr)
	}
	m = apply(t, m, special(tea.KeyEsc))
	if m.screen != screenMain {
		t.Fatalf("Esc should close add form")
	}

	// Invalid secret is rejected.
	m = apply(t, m, runes("a"))
	m = typeText(t, m, "BadSecret")
	m = apply(t, m, special(tea.KeyTab))
	m = typeText(t, m, "not base32!!")
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenAdd || !strings.Contains(m.addErr, "密钥无效") {
		t.Fatalf("invalid secret should be rejected, screen=%v err=%q", m.screen, m.addErr)
	}
	m = apply(t, m, special(tea.KeyEsc))

	// --- filter
	m = apply(t, m, runes("/"))
	if !m.filterMode {
		t.Fatalf("'/' should enter filter mode")
	}
	m = typeText(t, m, "git")
	if len(m.visible) != 1 || m.visible[0].Label != "GitHub:alice" {
		t.Fatalf("filter 'git' matched %+v", m.visible)
	}
	m = apply(t, m, special(tea.KeyEnter))
	if m.filterMode || len(m.visible) != 1 {
		t.Fatalf("Enter should keep filter applied")
	}
	m = apply(t, m, special(tea.KeyEsc))
	if m.filter != "" || len(m.visible) != 2 {
		t.Fatalf("Esc should clear filter, filter=%q visible=%d", m.filter, len(m.visible))
	}

	// --- rename selected (谷歌:张三 -> 谷歌-工作)
	selectLabel := func(m model, label string) int {
		for i, e := range m.visible {
			if e.Label == label {
				return i
			}
		}
		return -1
	}
	m.cursor = selectLabel(m, "谷歌:张三")
	m = apply(t, m, runes("r"))
	if m.screen != screenRename {
		t.Fatalf("'r' should open rename, got %v", m.screen)
	}
	for i := 0; i < 12; i++ {
		m = apply(t, m, special(tea.KeyBackspace))
	}
	m = typeText(t, m, "谷歌-工作")
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenMain {
		t.Fatalf("rename should return to main, got %v err=%q", m.screen, m.renameErr)
	}
	if m.visible[m.cursor].Label != "谷歌-工作" {
		t.Fatalf("renamed account should be selected, got %q", m.visible[m.cursor].Label)
	}
	accounts, err := storage.AccountsAll(pw)
	if err != nil {
		t.Fatalf("AccountsAll: %v", err)
	}
	if _, ok := accounts["谷歌-工作"]; !ok || len(accounts) != 2 {
		t.Fatalf("rename not persisted: %v", accounts)
	}

	// --- copy code to clipboard
	m.cursor = selectLabel(m, "GitHub:alice")
	if err := clipboard.WriteAll("probe"); err != nil {
		t.Logf("clipboard unavailable on this machine (%v); skipping copy assertion", err)
	} else {
		m = apply(t, m, special(tea.KeyEnter))
		if !strings.Contains(m.status, "已复制") {
			t.Fatalf("Enter should copy code, status=%q err=%v", m.status, m.statusErr)
		}
		if m.statusErr {
			t.Fatalf("copy failed: %s", m.status)
		}
	}

	// --- QR screen
	m = apply(t, m, runes("v"))
	if m.screen != screenQR {
		t.Fatalf("'v' should open QR screen, got %v", m.screen)
	}
	qrView := m.View()
	if qrView == "" {
		t.Fatalf("QR view is empty")
	}
	m = apply(t, m, special(tea.KeyEsc))
	if m.screen != screenMain {
		t.Fatalf("Esc should leave QR screen")
	}

	// --- help screen
	m = apply(t, m, runes("?"))
	if m.screen != screenHelp {
		t.Fatalf("'?' should open help")
	}
	if !strings.Contains(m.View(), "按键说明") {
		t.Fatalf("help view missing title")
	}
	m = apply(t, m, runes("x"))
	if m.screen != screenMain {
		t.Fatalf("any key should close help")
	}

	// --- delete with confirmation
	m.cursor = selectLabel(m, "GitHub:alice")
	m = apply(t, m, runes("d"))
	if m.screen != screenConfirmDelete {
		t.Fatalf("'d' should open delete confirmation")
	}
	m = apply(t, m, runes("n"))
	if m.screen != screenMain || len(m.all) != 2 {
		t.Fatalf("'n' should cancel delete")
	}
	m = apply(t, m, runes("d"))
	m = apply(t, m, runes("y"))
	if m.screen != screenMain || len(m.all) != 1 {
		t.Fatalf("'y' should delete account, count=%d", len(m.all))
	}
	if remaining, err := storage.AccountsAll(pw); err != nil {
		t.Fatalf("AccountsAll after delete: %v", err)
	} else if len(remaining) != 1 || remaining["谷歌-工作"].Digits != 6 {
		t.Fatalf("unexpected accounts after delete: %+v", remaining)
	}

	// --- lock and unlock
	m = apply(t, m, runes("l"))
	if m.screen != screenLogin {
		t.Fatalf("'l' should lock, got %v", m.screen)
	}
	if m.password != "" {
		t.Fatalf("password should be cleared after lock")
	}
	if !strings.Contains(m.View(), "解锁账号库") {
		t.Fatalf("login view missing title")
	}
	m = typeText(t, m, "wrong-password")
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenLogin || !strings.Contains(m.authErr, "主密码错误") {
		t.Fatalf("wrong password should fail, screen=%v err=%q", m.screen, m.authErr)
	}
	m = typeText(t, m, pw)
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenMain || len(m.all) != 1 {
		t.Fatalf("correct password should unlock, screen=%v count=%d err=%q", m.screen, len(m.all), m.authErr)
	}

	// --- main view fits the terminal
	view := m.View()
	lines := strings.Split(view, "\n")
	if len(lines) > m.height {
		t.Fatalf("main view has %d lines, terminal height %d", len(lines), m.height)
	}
	for i, l := range lines {
		if w := lipgloss.Width(l); w > m.width {
			t.Fatalf("main view line %d has width %d > %d: %q", i, w, m.width, l)
		}
	}

	// --- quit
	m = apply(t, m, runes("q"))
	if !m.quitting {
		t.Fatalf("'q' should set quitting")
	}
}

func TestImportThroughTUI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MFA_DB_PATH", filepath.Join(dir, "storage.db"))
	const pw = "import-pass"

	if err := storage.InitStore(pw); err != nil {
		t.Fatalf("InitStore: %v", err)
	}

	// Write a realistic Aegis-style plain text export.
	export := strings.Join([]string{
		"otpauth://totp/Google%3Aalice%40gmail.com?secret=JBSWY3DPEHPK3PXP&issuer=Google",
		"otpauth://totp/GitHub:bob?secret=AEBAGBAFAYDQQCIK&issuer=GitHub&algorithm=SHA256&digits=8&period=30",
		"otpauth://hotp/Legacy:hotp?secret=JBSWY3DPEHPK3PXP&issuer=Legacy&counter=1",
	}, "\n") + "\n"
	exportPath := filepath.Join(dir, "aegis-export.txt")
	if err := os.WriteFile(exportPath, []byte(export), 0600); err != nil {
		t.Fatalf("write export: %v", err)
	}

	m := newModel()
	m = apply(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.screen != screenLogin {
		t.Fatalf("existing database should open login screen, got %v", m.screen)
	}

	// Wrong password first, then the right one.
	m = typeText(t, m, "nope")
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenLogin || m.authErr == "" {
		t.Fatalf("wrong password should stay on login screen")
	}
	m = typeText(t, m, pw)
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenMain {
		t.Fatalf("unlock failed: screen=%v err=%q", m.screen, m.authErr)
	}

	// Import through the "i" screen; the path is pasted with surrounding quotes.
	m = apply(t, m, runes("i"))
	if m.screen != screenImport {
		t.Fatalf("'i' should open import screen, got %v", m.screen)
	}
	m = typeText(t, m, `"`+exportPath+`"`)
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenResult {
		t.Fatalf("import should show result screen, got %v (err=%q)", m.screen, m.pathErr)
	}
	if !strings.Contains(m.resultTitle, "2") {
		t.Fatalf("result title = %q, want 2 imported", m.resultTitle)
	}
	joined := strings.Join(m.resultLines, "\n")
	if !strings.Contains(joined, "Google:alice@gmail.com") || !strings.Contains(joined, "GitHub:bob") {
		t.Fatalf("result lines missing imported labels: %s", joined)
	}
	if !strings.Contains(joined, "hotp") {
		t.Fatalf("result lines should mention skipped hotp entry: %s", joined)
	}
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenMain || len(m.all) != 2 {
		t.Fatalf("back on main should show 2 accounts, screen=%v count=%d", m.screen, len(m.all))
	}

	// Re-importing the same file reports no new accounts.
	m = apply(t, m, runes("i"))
	m = typeText(t, m, exportPath)
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenResult || !strings.Contains(m.resultTitle, "没有新增") {
		t.Fatalf("repeat import should report no new accounts, screen=%v title=%q", m.screen, m.resultTitle)
	}
	m = apply(t, m, special(tea.KeyEsc))

	// Bad path stays on the import screen and shows an error.
	m = apply(t, m, runes("i"))
	m = typeText(t, m, filepath.Join(dir, "does-not-exist.txt"))
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenImport || m.pathErr == "" {
		t.Fatalf("missing file should show an error, screen=%v err=%q", m.screen, m.pathErr)
	}
	if strings.Contains(m.pathErr, "Error open file") {
		t.Fatalf("path error should be localized, got %q", m.pathErr)
	}
	m = apply(t, m, special(tea.KeyEsc))

	// Export through the "e" screen, overriding the default path.
	m = apply(t, m, runes("e"))
	if m.screen != screenExport {
		t.Fatalf("'e' should open export screen, got %v", m.screen)
	}
	outPath := filepath.Join(dir, "exported.txt")
	for i := 0; i < 120; i++ {
		m = apply(t, m, special(tea.KeyBackspace))
	}
	m = typeText(t, m, outPath)
	m = apply(t, m, special(tea.KeyEnter))
	if m.screen != screenResult || m.resultTitle != "导出成功" {
		t.Fatalf("export failed: screen=%v title=%q err=%q", m.screen, m.resultTitle, m.pathErr)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	if got := strings.Count(string(data), "otpauth://totp/"); got != 2 {
		t.Fatalf("export contains %d TOTP URIs, want 2", got)
	}

	// The QR page must render something sensible at 100x30.
	m = apply(t, m, special(tea.KeyEsc))
	m = apply(t, m, runes("v"))
	if m.screen != screenQR {
		t.Fatalf("'v' should open QR, got %v", m.screen)
	}
	qrView := m.View()
	if !strings.Contains(qrView, "二维码") {
		t.Fatalf("qr view missing title (terminal too small? need=%dx%d)", lipgloss.Width(qrView), len(strings.Split(qrView, "\n")))
	}
	for i, l := range strings.Split(qrView, "\n") {
		if w := lipgloss.Width(l); w > m.width {
			t.Fatalf("qr view line %d width %d > %d", i, w, m.width)
		}
	}
	if n := len(strings.Split(qrView, "\n")); n > m.height {
		t.Fatalf("qr view has %d lines, terminal height %d", n, m.height)
	}
	qrLines100 := strings.Split(qrView, "\n")
	t.Logf("QR view rendered in %d lines at 100x30", len(qrLines100))

	// At a standard 80x24 terminal the QR must still fit completely.
	m = apply(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	qrView80 := m.View()
	if strings.Contains(qrView80, "窗口太小") {
		t.Fatalf("QR should fit an 80x24 terminal, got too-small message:\n%s", qrView80)
	}
	if n := len(strings.Split(qrView80, "\n")); n > 24 {
		t.Fatalf("QR view at 80x24 has %d lines", n)
	}
	for i, l := range strings.Split(qrView80, "\n") {
		if w := lipgloss.Width(l); w > 80 {
			t.Fatalf("qr view line %d width %d > 80", i, w)
		}
	}
	t.Logf("QR view rendered in %d lines at 80x24", len(strings.Split(qrView80, "\n")))
}
