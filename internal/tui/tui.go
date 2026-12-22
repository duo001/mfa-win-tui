// Package tui implements the interactive terminal user interface of mfa.
package tui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mfa/internal/models"
	"mfa/internal/storage"
	"mfa/internal/totp"
)

// Run starts the interactive TUI on the terminal's alternate screen.
func Run() error {
	m := newModel()
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

var algos = []string{"SHA1", "SHA256", "SHA512"}

type screen int

const (
	screenLogin screen = iota
	screenSetup
	screenMain
	screenAdd
	screenRename
	screenImport
	screenExport
	screenConfirmDelete
	screenResult
	screenQR
	screenHelp
)

const (
	addFieldLabel = iota
	addFieldSecret
	addFieldDigits
	addFieldPeriod
	addFieldAlgo
	addFieldCount
)

type accountEntry struct {
	Label   string
	Account models.Account
}

type tickMsg time.Time

type model struct {
	width, height int
	dbPath        string
	screen        screen

	// authentication
	passwordInput textinput.Model
	confirmInput  textinput.Model
	setupField    int
	authErr       string
	password      string

	// vault / list
	all         []accountEntry
	visible     []accountEntry
	cursor      int
	filter      string
	filterMode  bool
	filterInput textinput.Model

	// add form: addInputs = [label, secret, period]
	addInputs []textinput.Model
	addDigits int
	addAlgo   int
	addFocus  int
	addErr    string

	// rename
	renameInput  textinput.Model
	renameTarget string
	renameErr    string

	// import / export
	pathInput textinput.Model
	pathErr   string

	// delete confirmation
	deleteTarget string

	// result page
	resultTitle  string
	resultLines  []string
	resultOK     bool
	resultScroll int

	// QR page
	qrURI   string
	qrLabel string

	// status toast
	status      string
	statusErr   bool
	statusUntil time.Time

	quitting bool
}

func newTextInput(placeholder string, masked bool) textinput.Model {
	ti := textinput.New()
	ti.Prompt = "› "
	ti.Placeholder = placeholder
	ti.CharLimit = 512
	ti.Width = 36
	ti.PromptStyle = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	ti.TextStyle = lipgloss.NewStyle().Foreground(colText)
	ti.PlaceholderStyle = lipgloss.NewStyle().Foreground(colMuted)
	ti.Cursor.Style = lipgloss.NewStyle().Foreground(colAccent)
	if masked {
		ti.EchoMode = textinput.EchoPassword
		ti.EchoCharacter = '•'
	}
	return ti
}

func newModel() model {
	m := model{
		width:         80,
		height:        24,
		passwordInput: newTextInput("输入主密码", true),
		confirmInput:  newTextInput("再次输入主密码", true),
		filterInput:   newTextInput("输入关键字筛选账号", false),
		renameInput:   newTextInput("新的标签名", false),
		pathInput:     newTextInput("", false),
	}
	m.dbPath = storage.GetDbPath()
	if storage.DatabaseExists() {
		m.screen = screenLogin
		m.passwordInput.Focus()
	} else {
		m.screen = screenSetup
		m.passwordInput.Focus()
	}
	m.filterInput.CharLimit = 0
	m.pathInput.CharLimit = 0
	m.refreshInputWidths()
	return m
}

func (m *model) refreshInputWidths() {
	authW := clampInt(m.width-18, 18, 44)
	m.passwordInput.Width = authW
	m.confirmInput.Width = authW
	m.renameInput.Width = clampInt(m.width-18, 18, 50)
	m.filterInput.Width = clampInt(m.width-16, 12, 80)
	m.pathInput.Width = clampInt(m.width-18, 16, 86)
	if len(m.addInputs) == 3 {
		w := clampInt(m.width-22, 18, 42)
		m.addInputs[0].Width = w
		m.addInputs[1].Width = w
		m.addInputs[2].Width = 8
	}
}

func (m model) Init() tea.Cmd {
	switch m.screen {
	case screenLogin, screenSetup:
		return tea.Batch(tick(), m.passwordInput.Focus())
	}
	return tick()
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.refreshInputWidths()
		return m, nil

	case tickMsg:
		if m.status != "" && !time.Now().Before(m.statusUntil) {
			m.status = ""
		}
		return m, tick()

	case tea.KeyMsg:
		return m.handleKey(msg)

	default:
		// Forward cursor blink and paste results to the focused text input
		// only. (Paste messages are broadcast by Bubble Tea and would
		// otherwise be inserted into hidden inputs as well.)
		var cmds []tea.Cmd
		update := func(ti *textinput.Model) {
			if !ti.Focused() {
				return
			}
			var cmd tea.Cmd
			*ti, cmd = ti.Update(msg)
			cmds = append(cmds, cmd)
		}
		update(&m.passwordInput)
		update(&m.confirmInput)
		update(&m.filterInput)
		update(&m.renameInput)
		update(&m.pathInput)
		for i := range m.addInputs {
			update(&m.addInputs[i])
		}
		return m, tea.Batch(cmds...)
	}
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		m.quitting = true
		return m, tea.Quit
	}

	switch m.screen {
	case screenLogin:
		return m.updateLogin(msg, key)
	case screenSetup:
		return m.updateSetup(msg, key)
	case screenMain:
		if m.filterMode {
			return m.updateFilter(msg, key)
		}
		return m.updateMain(msg, key)
	case screenAdd:
		return m.updateAdd(msg, key)
	case screenRename:
		return m.updateRename(msg, key)
	case screenImport:
		return m.updateImport(msg, key)
	case screenExport:
		return m.updateExport(msg, key)
	case screenConfirmDelete:
		return m.updateConfirmDelete(msg, key)
	case screenResult:
		return m.updateResult(msg, key)
	case screenQR:
		return m.updateQR(msg, key)
	case screenHelp:
		return m.updateHelp(msg, key)
	}
	return m, nil
}

// ---------------------------------------------------------------------------
// authentication
// ---------------------------------------------------------------------------

func (m model) updateLogin(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "enter":
		pw := m.passwordInput.Value()
		if pw == "" {
			m.authErr = "请输入主密码"
			return m, nil
		}
		accounts, err := storage.AccountsAll(pw)
		if err != nil {
			m.authErr = "主密码错误，请重试"
			m.passwordInput.SetValue("")
			return m, nil
		}
		m.password = pw
		m.authErr = ""
		m.passwordInput.Blur()
		m.passwordInput.SetValue("")
		m.filter = ""
		m.filterInput.SetValue("")
		m.filterMode = false
		m.cursor = 0
		m.setEntries(accounts, "")
		m.screen = screenMain
		if len(m.all) == 0 {
			m.setStatus("账号库为空，按 i 导入或按 a 添加账号", false)
		} else {
			m.setStatus(fmt.Sprintf("已解锁，共 %d 个账号", len(m.all)), false)
		}
		return m, nil
	case "esc":
		m.passwordInput.SetValue("")
		m.authErr = ""
		return m, nil
	}
	m.authErr = ""
	var cmd tea.Cmd
	m.passwordInput, cmd = m.passwordInput.Update(msg)
	return m, cmd
}

func (m model) updateSetup(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "tab", "down", "shift+tab", "up":
		m.authErr = ""
		if m.setupField == 0 {
			m.setupField = 1
			m.passwordInput.Blur()
			cmd := m.confirmInput.Focus()
			return m, cmd
		}
		m.setupField = 0
		m.confirmInput.Blur()
		cmd := m.passwordInput.Focus()
		return m, cmd

	case "enter":
		if m.setupField == 0 {
			if strings.TrimSpace(m.passwordInput.Value()) == "" {
				m.authErr = "主密码不能为空（也不能全是空格）"
				return m, nil
			}
			m.authErr = ""
			m.setupField = 1
			m.passwordInput.Blur()
			cmd := m.confirmInput.Focus()
			return m, cmd
		}
		pw := m.passwordInput.Value()
		if m.confirmInput.Value() != pw {
			m.authErr = "两次输入的密码不一致，请重新输入确认密码"
			m.confirmInput.SetValue("")
			return m, nil
		}
		if err := storage.InitStore(pw); err != nil {
			m.authErr = "创建账号库失败：" + friendlyErr(err)
			return m, nil
		}
		m.password = pw
		m.authErr = ""
		m.passwordInput.Blur()
		m.confirmInput.Blur()
		m.passwordInput.SetValue("")
		m.confirmInput.SetValue("")
		m.screen = screenMain
		m.setEntries(models.AccountsDecode{}, "")
		m.setStatus("账号库已创建，按 i 导入或按 a 添加账号", false)
		return m, nil

	case "esc":
		if m.setupField == 1 {
			m.setupField = 0
			m.confirmInput.Blur()
			cmd := m.passwordInput.Focus()
			return m, cmd
		}
		return m, nil
	}

	m.authErr = ""
	var cmd tea.Cmd
	if m.setupField == 0 {
		m.passwordInput, cmd = m.passwordInput.Update(msg)
	} else {
		m.confirmInput, cmd = m.confirmInput.Update(msg)
	}
	return m, cmd
}

// ---------------------------------------------------------------------------
// vault helpers
// ---------------------------------------------------------------------------

func (m *model) setEntries(accounts models.AccountsDecode, selectLabel string) {
	entries := make([]accountEntry, 0, len(accounts))
	for label, acc := range accounts {
		entries = append(entries, accountEntry{Label: label, Account: acc})
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := strings.ToLower(entries[i].Label), strings.ToLower(entries[j].Label)
		if a != b {
			return a < b
		}
		return entries[i].Label < entries[j].Label
	})
	m.all = entries
	m.applyFilter()
	if selectLabel != "" {
		for i, e := range m.visible {
			if e.Label == selectLabel {
				m.cursor = i
				return
			}
		}
	}
	m.clampCursor()
}

func (m *model) clampCursor() {
	if m.cursor >= len(m.visible) {
		m.cursor = len(m.visible) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m *model) applyFilter() {
	q := strings.ToLower(strings.TrimSpace(m.filter))
	if q == "" {
		m.visible = append([]accountEntry(nil), m.all...)
	} else {
		m.visible = make([]accountEntry, 0, len(m.all))
		for _, e := range m.all {
			if strings.Contains(strings.ToLower(e.Label), q) {
				m.visible = append(m.visible, e)
			}
		}
	}
	m.clampCursor()
}

func (m *model) reload(selectLabel string) bool {
	accounts, err := storage.AccountsAll(m.password)
	if err != nil {
		m.setStatus("读取账号库失败："+friendlyErr(err), true)
		return false
	}
	m.setEntries(accounts, selectLabel)
	return true
}

func (m model) selected() (accountEntry, bool) {
	if m.cursor >= 0 && m.cursor < len(m.visible) {
		return m.visible[m.cursor], true
	}
	return accountEntry{}, false
}

func (m *model) setStatus(text string, isErr bool) {
	m.status = text
	m.statusErr = isErr
	m.statusUntil = time.Now().Add(3 * time.Second)
}

func labelExists(entries []accountEntry, label string) bool {
	for _, e := range entries {
		if e.Label == label {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// main screen
// ---------------------------------------------------------------------------

func (m model) updateMain(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q":
		m.quitting = true
		return m, tea.Quit

	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.visible)-1 {
			m.cursor++
		}
	case "pgup":
		m.cursor -= m.listRows()
		m.clampCursor()
	case "pgdown":
		m.cursor += m.listRows()
		m.clampCursor()
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = len(m.visible) - 1
		m.clampCursor()

	case "enter":
		return m.copySelected()

	case "a":
		m.resetAddForm()
		m.screen = screenAdd
		return m, m.addInputs[0].Focus()

	case "i":
		m.pathInput = newTextInput("Aegis txt / 二维码图片路径 / otpauth-migration:// 链接", false)
		m.pathInput.CharLimit = 0
		m.pathInput.Width = clampInt(m.width-18, 16, 86)
		m.pathErr = ""
		m.screen = screenImport
		return m, m.pathInput.Focus()

	case "e":
		if len(m.all) == 0 {
			m.setStatus("没有可导出的账号", true)
			return m, nil
		}
		def := filepath.Join(filepath.Dir(m.dbPath), "mfa-export-"+time.Now().Format("20060102-150405")+".txt")
		m.pathInput = newTextInput("导出文件路径", false)
		m.pathInput.CharLimit = 0
		m.pathInput.Width = clampInt(m.width-18, 16, 86)
		m.pathInput.SetValue(def)
		m.pathErr = ""
		m.screen = screenExport
		return m, m.pathInput.Focus()

	case "r":
		entry, ok := m.selected()
		if !ok {
			return m, nil
		}
		m.renameTarget = entry.Label
		m.renameInput = newTextInput("新的标签名", false)
		m.renameInput.CharLimit = 128
		m.renameInput.Width = clampInt(m.width-18, 18, 50)
		m.renameInput.SetValue(entry.Label)
		m.renameErr = ""
		m.screen = screenRename
		return m, m.renameInput.Focus()

	case "d":
		entry, ok := m.selected()
		if !ok {
			return m, nil
		}
		m.deleteTarget = entry.Label
		m.screen = screenConfirmDelete

	case "v":
		entry, ok := m.selected()
		if !ok {
			return m, nil
		}
		m.openQR(entry)

	case "/":
		m.filterMode = true
		m.filterInput.SetValue(m.filter)
		m.filterInput.SetCursor(len([]rune(m.filter)))
		return m, m.filterInput.Focus()

	case "esc":
		if m.filter != "" {
			m.filter = ""
			m.filterInput.SetValue("")
			m.applyFilter()
			m.cursor = 0
		}

	case "l", "L":
		return m.lock()

	case "?":
		m.screen = screenHelp
	}
	return m, nil
}

func (m model) updateFilter(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.filterMode = false
		m.filterInput.Blur()
		m.filter = ""
		m.filterInput.SetValue("")
		m.applyFilter()
		m.cursor = 0
		return m, nil
	case "enter":
		m.filterMode = false
		m.filterInput.Blur()
		m.filter = m.filterInput.Value()
		m.applyFilter()
		m.cursor = 0
		return m, nil
	}
	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.filter = m.filterInput.Value()
	m.applyFilter()
	m.cursor = 0
	return m, cmd
}

func (m model) copySelected() (tea.Model, tea.Cmd) {
	entry, ok := m.selected()
	if !ok {
		m.setStatus("没有可复制的账号", true)
		return m, nil
	}
	code, _, left := totp.GenerateCode(entry.Account)
	if code == "" {
		m.setStatus("生成验证码失败", true)
		return m, nil
	}
	if err := clipboard.WriteAll(code); err != nil {
		m.setStatus(fmt.Sprintf("验证码 %s（写入剪贴板失败：%v）", formatCode(code), err), true)
		return m, nil
	}
	m.setStatus(fmt.Sprintf("已复制 %s 的验证码 %s（剩余 %d 秒）", entry.Label, formatCode(code), left), false)
	return m, nil
}

func (m model) lock() (tea.Model, tea.Cmd) {
	m.password = ""
	m.all = nil
	m.visible = nil
	m.cursor = 0
	m.filter = ""
	m.filterMode = false
	m.filterInput.SetValue("")
	m.filterInput.Blur()
	m.status = ""
	m.authErr = ""
	m.passwordInput = newTextInput("输入主密码", true)
	m.refreshInputWidths()
	m.screen = screenLogin
	return m, m.passwordInput.Focus()
}

// ---------------------------------------------------------------------------
// add account
// ---------------------------------------------------------------------------

func (m *model) resetAddForm() {
	label := newTextInput("例如 GitHub:alice 或 公司VPN", false)
	label.CharLimit = 128
	secret := newTextInput("Base32 密钥，例如 JBSWY3DPEHPK3PXP", false)
	secret.CharLimit = 256
	period := newTextInput("30", false)
	period.CharLimit = 6
	period.SetValue("30")
	m.addInputs = []textinput.Model{label, secret, period}
	m.addDigits = 6
	m.addAlgo = 0
	m.addFocus = addFieldLabel
	m.addErr = ""
	m.refreshInputWidths()
}

func (m *model) blurAddInputs() {
	for i := range m.addInputs {
		m.addInputs[i].Blur()
	}
}

func (m model) updateAdd(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.blurAddInputs()
		m.screen = screenMain
		return m, nil
	case "tab", "down":
		return m.moveAddFocus(1)
	case "shift+tab", "up":
		return m.moveAddFocus(-1)
	case "enter":
		return m.submitAdd()
	case "left", "right", " ":
		if m.addFocus == addFieldDigits {
			if m.addDigits == 6 {
				m.addDigits = 8
			} else {
				m.addDigits = 6
			}
			return m, nil
		}
		if m.addFocus == addFieldAlgo {
			if key == "left" {
				m.addAlgo = (m.addAlgo + len(algos) - 1) % len(algos)
			} else {
				m.addAlgo = (m.addAlgo + 1) % len(algos)
			}
			return m, nil
		}
	}

	idx := -1
	switch m.addFocus {
	case addFieldLabel:
		idx = 0
	case addFieldSecret:
		idx = 1
	case addFieldPeriod:
		idx = 2
	}
	if idx < 0 {
		return m, nil
	}
	m.addErr = ""
	var cmd tea.Cmd
	m.addInputs[idx], cmd = m.addInputs[idx].Update(msg)
	return m, cmd
}

func (m model) moveAddFocus(delta int) (tea.Model, tea.Cmd) {
	m.addErr = ""
	m.blurAddInputs()
	next := (m.addFocus + delta + addFieldCount) % addFieldCount
	m.addFocus = next
	var cmd tea.Cmd
	switch next {
	case addFieldLabel:
		cmd = m.addInputs[0].Focus()
	case addFieldSecret:
		cmd = m.addInputs[1].Focus()
	case addFieldPeriod:
		cmd = m.addInputs[2].Focus()
	}
	return m, cmd
}

func (m model) submitAdd() (tea.Model, tea.Cmd) {
	label := strings.TrimSpace(m.addInputs[0].Value())
	if label == "" {
		m.addErr = "标签不能为空"
		return m, nil
	}
	if labelExists(m.all, label) {
		m.addErr = "标签已存在，请换一个名字"
		return m, nil
	}

	secret := strings.ToUpper(strings.Join(strings.Fields(m.addInputs[1].Value()), ""))
	if secret == "" {
		m.addErr = "密钥不能为空"
		return m, nil
	}
	if !totp.ValidSecret(secret) {
		m.addErr = "密钥无效：应为 Base32 字符（A–Z、2–7，可含 =）"
		return m, nil
	}

	period := 30
	if p := strings.TrimSpace(m.addInputs[2].Value()); p != "" {
		v, err := strconv.Atoi(p)
		if err != nil || v < 1 || v > 3600 {
			m.addErr = "周期应为 1–3600 之间的整数（秒）"
			return m, nil
		}
		period = v
	}

	account := models.NewAccount(secret, m.addDigits, period, algos[m.addAlgo])
	if err := storage.AccountAdd(label, m.password, account); err != nil {
		m.addErr = friendlyErr(err)
		return m, nil
	}

	m.blurAddInputs()
	m.reload(label)
	m.screen = screenMain
	m.setStatus(fmt.Sprintf("已添加 “%s”", label), false)
	return m, nil
}

// ---------------------------------------------------------------------------
// rename
// ---------------------------------------------------------------------------

func (m model) updateRename(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.renameInput.Blur()
		m.screen = screenMain
		return m, nil
	case "enter":
		newLabel := strings.TrimSpace(m.renameInput.Value())
		if newLabel == "" {
			m.renameErr = "新标签不能为空"
			return m, nil
		}
		if newLabel == m.renameTarget {
			m.renameInput.Blur()
			m.screen = screenMain
			return m, nil
		}
		if err := storage.AccountRename(m.renameTarget, newLabel, m.password); err != nil {
			m.renameErr = friendlyErr(err)
			return m, nil
		}
		old := m.renameTarget
		m.renameInput.Blur()
		m.reload(newLabel)
		m.screen = screenMain
		m.setStatus(fmt.Sprintf("已重命名 “%s” → “%s”", old, newLabel), false)
		return m, nil
	}
	m.renameErr = ""
	var cmd tea.Cmd
	m.renameInput, cmd = m.renameInput.Update(msg)
	return m, cmd
}

// ---------------------------------------------------------------------------
// import / export
// ---------------------------------------------------------------------------

func (m model) updateImport(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.pathInput.Blur()
		m.screen = screenMain
		return m, nil
	case "enter":
		source := strings.TrimSpace(m.pathInput.Value())
		if len(source) >= 2 && source[0] == '"' && source[len(source)-1] == '"' {
			source = strings.TrimSpace(source[1 : len(source)-1])
		}
		if source == "" {
			m.pathErr = "请输入文件路径、图片路径或 URI"
			return m, nil
		}
		report, err := storage.AccountImportReport(source, m.password)
		if err != nil {
			m.pathErr = friendlyErr(err)
			return m, nil
		}
		m.pathInput.Blur()
		selectLabel := ""
		if len(report.Imported) > 0 {
			selectLabel = report.Imported[0]
		}
		m.reload(selectLabel)
		m.showImportResult(report)
		return m, nil
	}
	m.pathErr = ""
	var cmd tea.Cmd
	m.pathInput, cmd = m.pathInput.Update(msg)
	return m, cmd
}

func (m *model) showImportResult(report storage.ImportReport) {
	m.resultOK = len(report.Imported) > 0
	m.resultScroll = 0
	m.resultLines = nil
	m.screen = screenResult

	if len(report.Imported) > 0 {
		m.resultTitle = fmt.Sprintf("导入完成，新增 %d 个账号", len(report.Imported))
		for _, label := range report.Imported {
			m.resultLines = append(m.resultLines, "  + "+label)
		}
	} else {
		m.resultTitle = "没有新增账号"
		if len(report.Messages) == 0 {
			m.resultLines = append(m.resultLines, "文件中没有找到可导入的 otpauth:// 条目。")
		}
	}
	if len(report.Messages) > 0 {
		if len(m.resultLines) > 0 {
			m.resultLines = append(m.resultLines, "")
		}
		m.resultLines = append(m.resultLines, "提示：")
		for _, msg := range report.Messages {
			m.resultLines = append(m.resultLines, "  · "+localizeMessage(msg))
		}
	}
}

func localizeMessage(msg string) string {
	switch {
	case strings.HasPrefix(msg, "Skip: "):
		return "跳过：" + strings.TrimPrefix(msg, "Skip: ")
	case strings.HasPrefix(msg, "Warning: "):
		return "提示：" + strings.TrimPrefix(msg, "Warning: ")
	}
	return msg
}

func (m model) updateExport(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.pathInput.Blur()
		m.screen = screenMain
		return m, nil
	case "enter":
		path := strings.TrimSpace(m.pathInput.Value())
		if len(path) >= 2 && path[0] == '"' && path[len(path)-1] == '"' {
			path = strings.TrimSpace(path[1 : len(path)-1])
		}
		if path == "" {
			m.pathErr = "请输入导出文件路径"
			return m, nil
		}
		if err := storage.AccountExport(path, m.password); err != nil {
			m.pathErr = friendlyErr(err)
			return m, nil
		}
		m.pathInput.Blur()
		m.resultOK = true
		m.resultScroll = 0
		m.resultTitle = "导出成功"
		m.resultLines = []string{
			fmt.Sprintf("已将 %d 个账号导出到：", len(m.all)),
			"  " + path,
			"",
			"注意：导出文件包含明文密钥，使用完毕后请立即删除。",
		}
		m.screen = screenResult
		return m, nil
	}
	m.pathErr = ""
	var cmd tea.Cmd
	m.pathInput, cmd = m.pathInput.Update(msg)
	return m, cmd
}

// ---------------------------------------------------------------------------
// delete / result / QR / help
// ---------------------------------------------------------------------------

func (m model) updateConfirmDelete(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "y", "Y", "enter":
		target := m.deleteTarget
		m.screen = screenMain
		if err := storage.AccountDelete(target, m.password); err != nil {
			m.setStatus("删除失败："+friendlyErr(err), true)
			return m, nil
		}
		m.reload("")
		m.setStatus(fmt.Sprintf("已删除 “%s”", target), false)
		return m, nil
	case "n", "N", "esc":
		m.screen = screenMain
		return m, nil
	}
	return m, nil
}

func (m model) updateResult(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "enter", "esc", "q":
		m.screen = screenMain
	case "up", "k":
		if m.resultScroll > 0 {
			m.resultScroll--
		}
	case "down", "j":
		if m.resultScroll < len(m.resultLines)-1 {
			m.resultScroll++
		}
	case "home", "g":
		m.resultScroll = 0
	case "end", "G":
		m.resultScroll = maxInt(0, len(m.resultLines)-1)
	}
	return m, nil
}

func (m *model) openQR(entry accountEntry) {
	m.qrURI = totp.UriGen(entry.Label, entry.Account)
	m.qrLabel = entry.Label
	m.screen = screenQR
}

func (m model) updateQR(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "enter", "q":
		m.screen = screenMain
		m.qrURI = ""
	}
	return m, nil
}

func (m model) updateHelp(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	m.screen = screenMain
	return m, nil
}

// ---------------------------------------------------------------------------
// small helpers
// ---------------------------------------------------------------------------

func friendlyErr(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "invalid password"):
		return "主密码错误"
	case strings.Contains(msg, "label exists"):
		return "标签已存在"
	case strings.Contains(msg, "already exists"):
		return "名称已存在"
	case strings.Contains(msg, "does not exist"):
		return "账号不存在"
	case strings.Contains(msg, "2fa code not valid"):
		return "密钥无效"
	case strings.Contains(msg, "Error open file"):
		return "无法打开文件，请检查路径是否正确"
	case strings.Contains(msg, "cannot find the file"), strings.Contains(msg, "no such file"):
		return "找不到文件，请检查路径是否正确"
	}
	return msg
}

func formatCode(code string) string {
	n := len(code)
	if n >= 6 && n%2 == 0 {
		mid := n / 2
		return code[:mid] + " " + code[mid:]
	}
	return code
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func padRight(s string, width int) string {
	if w := lipgloss.Width(s); w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}

// listRows is the number of account rows that fit between the header and the
// details/status/help footer.
func (m model) listRows() int {
	rows := m.height - 8
	if rows < 3 {
		rows = 3
	}
	return rows
}
