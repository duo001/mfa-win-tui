package tui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"rsc.io/qr"

	"mfa/internal/totp"
)

// View renders the whole terminal screen for the current screen.
func (m model) View() string {
	if m.quitting {
		return ""
	}
	switch m.screen {
	case screenLogin:
		return m.loginView()
	case screenSetup:
		return m.setupView()
	case screenMain:
		return m.mainView()
	case screenAdd:
		return m.addView()
	case screenRename:
		return m.renameView()
	case screenImport:
		return m.importView()
	case screenExport:
		return m.exportView()
	case screenConfirmDelete:
		return m.confirmView()
	case screenResult:
		return m.resultView()
	case screenQR:
		return m.qrView()
	case screenHelp:
		return m.helpView()
	}
	return ""
}

func (m model) banner() string {
	return styleBanner.Render(strings.Join([]string{
		"███╗   ███╗███████╗ █████╗ ",
		"████╗ ████║██╔════╝██╔══██╗",
		"██╔████╔██║█████╗  ███████║",
		"██║╚██╔╝██║██╔══╝  ██╔══██║",
		"██║ ╚═╝ ██║██║     ██║  ██║",
		"╚═╝     ╚═╝╚═╝     ╚═╝  ╚═╝",
	}, "\n"))
}

func (m model) authView(card string) string {
	parts := []string{}
	if m.height >= 24 && m.width >= 46 {
		parts = append(parts, m.banner(), "", styleMuted.Render("离线两步验证管理器"), "")
	}
	parts = append(parts, card)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, strings.Join(parts, "\n"))
}

func fieldLabel(text string, focused bool) string {
	if focused {
		return styleKey.Render("▸ " + text)
	}
	return styleMuted.Render("  " + text)
}

func (m model) loginView() string {
	m.passwordInput.Width = clampInt(m.width-22, 18, 40)
	hint := styleMuted.Render("输入主密码以解锁本地账号库")
	if m.authErr != "" {
		hint = styleErr.Render("✗ " + m.authErr)
	}
	content := strings.Join([]string{
		styleTitle.Render("解锁账号库"),
		"",
		fieldLabel("主密码", true),
		m.passwordInput.View(),
		"",
		hint,
		"",
		styleMuted.Render("Enter 解锁") + "   " + styleMuted.Render("Ctrl+C 退出"),
	}, "\n")
	return m.authView(styleCard.Render(content))
}

func (m model) setupView() string {
	w := clampInt(m.width-24, 18, 40)
	m.passwordInput.Width = w
	m.confirmInput.Width = w

	hint := styleMuted.Render("Tab 切换输入框")
	if m.authErr != "" {
		hint = styleErr.Render("✗ " + m.authErr)
	}
	content := strings.Join([]string{
		styleTitle.Render("首次使用 · 设置主密码"),
		"",
		styleText.Render("账号库尚未创建，请设置一个主密码来加密保存账号。"),
		styleMuted.Render("主密码不会被保存也无法找回，请务必记牢。"),
		"",
		fieldLabel("主密码", m.setupField == 0),
		m.passwordInput.View(),
		"",
		fieldLabel("确认主密码", m.setupField == 1),
		m.confirmInput.View(),
		"",
		hint,
		"",
		styleMuted.Render("Enter 下一步 / 创建") + "   " + styleMuted.Render("Ctrl+C 退出"),
	}, "\n")
	return m.authView(styleCard.Render(content))
}

// ---------------------------------------------------------------------------
// main screen
// ---------------------------------------------------------------------------

func (m model) mainView() string {
	var b strings.Builder

	left := styleLogo.Render("◆ mfa") + "  " + styleMuted.Render("两步验证管理器")
	right := styleMuted.Render(fmt.Sprintf("%d 个账号", len(m.all)))
	b.WriteString(spread(left, right, m.width))
	b.WriteString("\n")
	b.WriteString(styleRule.Render(strings.Repeat("─", maxInt(1, m.width))))
	b.WriteString("\n")

	if m.filterMode {
		m.filterInput.Width = clampInt(m.width-16, 12, 80)
		b.WriteString(styleKey.Render("搜索 ") + m.filterInput.View())
	} else if m.filter != "" {
		b.WriteString(styleMuted.Render("筛选：") + styleKey.Render(m.filter) + styleMuted.Render("   （按 / 修改，Esc 清除）"))
	} else {
		b.WriteString(styleMuted.Render("按 / 搜索账号"))
	}
	b.WriteString("\n\n")

	rows := m.listRows()
	b.WriteString(m.renderList(rows))
	b.WriteString("\n")

	if entry, ok := m.selected(); ok {
		_, next, _ := totp.GenerateCode(entry.Account)
		meta := fmt.Sprintf("%s · %d 位 · %d 秒", strings.ToUpper(entry.Account.Algorithm), entry.Account.Digits, entry.Account.Period)
		line := styleBold.Render(entry.Label) + "  " + styleMuted.Render(meta)
		if next != "" {
			line += styleMuted.Render(" · 下一个 ") + styleText.Render(formatCode(next))
		}
		if len(m.visible) > rows {
			line += styleMuted.Render(fmt.Sprintf("   [%d/%d]", m.cursor+1, len(m.visible)))
		}
		b.WriteString(ansi.Truncate(line, maxInt(10, m.width), "…"))
	} else {
		b.WriteString(" ")
	}
	b.WriteString("\n")

	if m.status != "" {
		var line string
		if m.statusErr {
			line = styleErr.Render("✗ " + m.status)
		} else {
			line = styleOK.Render("✓ " + m.status)
		}
		b.WriteString(ansi.Truncate(line, maxInt(10, m.width), "…"))
	} else {
		b.WriteString(" ")
	}
	b.WriteString("\n")

	b.WriteString(helpLine([][2]string{{"↑↓", "选择"}, {"Enter", "复制"}, {"/", "搜索"}, {"a", "添加"}, {"i", "导入"}, {"e", "导出"}}))
	b.WriteString("\n")
	b.WriteString(helpLine([][2]string{{"r", "重命名"}, {"d", "删除"}, {"v", "二维码"}, {"l", "锁定"}, {"?", "帮助"}, {"q", "退出"}}))

	return b.String()
}

func helpLine(items [][2]string) string {
	var b strings.Builder
	for i, it := range items {
		if i > 0 {
			b.WriteString("  ")
		}
		b.WriteString(styleKey.Render(it[0]))
		b.WriteString(" ")
		b.WriteString(styleMuted.Render(it[1]))
	}
	return b.String()
}

func (m model) renderList(rows int) string {
	if len(m.all) == 0 {
		lines := []string{
			styleMuted.Render("暂无账号。"),
			"",
			styleText.Render("按 ") + styleKey.Render("i") + styleText.Render(" 导入 Aegis 导出的 txt 或谷歌身份验证器二维码截图"),
			styleText.Render("按 ") + styleKey.Render("a") + styleText.Render(" 手动添加账号，按 ") + styleKey.Render("?") + styleText.Render(" 查看帮助"),
		}
		return strings.Join(padLines(lines, rows), "\n")
	}
	if len(m.visible) == 0 {
		lines := []string{
			styleWarn.Render("没有匹配 “" + m.filter + "” 的账号"),
			styleMuted.Render("按 Esc 清除筛选"),
		}
		return strings.Join(padLines(lines, rows), "\n")
	}

	start := 0
	if m.cursor >= rows {
		start = m.cursor - rows + 1
	}
	end := start + rows
	if end > len(m.visible) {
		end = len(m.visible)
	}

	out := make([]string, 0, rows)
	for i := start; i < end; i++ {
		out = append(out, m.renderAccountRow(m.visible[i], i == m.cursor))
	}
	return strings.Join(padLines(out, rows), "\n")
}

func (m model) renderAccountRow(e accountEntry, selected bool) string {
	prefix := "  "
	if selected {
		prefix = styleSelected.Render("▌ ")
	}

	code, _, left := totp.GenerateCode(e.Account)
	period := e.Account.Period
	if period <= 0 {
		period = 30
	}

	var codeStyle, barStyle lipgloss.Style
	codeText := code
	if code == "" {
		codeStyle, barStyle = styleCodeMuted, styleCodeMuted
		codeText = "------"
	} else {
		switch {
		case left <= 5:
			codeStyle, barStyle = styleCodeRed, styleCodeRed
		case left <= 10:
			codeStyle, barStyle = styleCodeYellow, styleCodeYellow
		default:
			codeStyle, barStyle = styleCodeGreen, styleCodeGreen
		}
	}

	codeField := lipgloss.NewStyle().Width(9).Align(lipgloss.Right).Render(codeStyle.Render(formatCode(codeText)))

	ratio := float64(left) / float64(period)
	if code == "" {
		ratio = 0
	}
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	filled := int(math.Round(ratio * 8))
	if filled < 0 {
		filled = 0
	}
	if filled > 8 {
		filled = 8
	}
	bar := barStyle.Render(strings.Repeat("█", filled) + strings.Repeat("░", 8-filled))

	secText := fmt.Sprintf("%ds", left)
	if code == "" {
		secText = "--"
	}
	secField := lipgloss.NewStyle().Width(4).Align(lipgloss.Right).Render(styleMuted.Render(secText))

	right := codeField + "  " + bar + " " + secField

	// 2 (prefix) + label + 2 (gap) + 24 (right block)
	labelWidth := m.width - 2 - 24 - 2
	if labelWidth < 8 {
		labelWidth = 8
	}
	label := ansi.Truncate(e.Label, labelWidth, "…")
	label = padRight(label, labelWidth)

	var labelRendered string
	if selected {
		labelRendered = styleSelected.Render(label)
	} else {
		labelRendered = styleText.Render(label)
	}
	return prefix + labelRendered + "  " + right
}

func padLines(lines []string, rows int) []string {
	if len(lines) > rows {
		return lines[:rows]
	}
	for len(lines) < rows {
		lines = append(lines, "")
	}
	return lines
}

func spread(left, right string, width int) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

// ---------------------------------------------------------------------------
// forms
// ---------------------------------------------------------------------------

func (m model) addView() string {
	m.refreshInputWidths()

	toggle := func(text string, focused bool) string {
		if focused {
			return styleKey.Render("  ◀ " + text + " ▶")
		}
		return styleText.Render("  ◀ " + text + " ▶")
	}

	hint := styleMuted.Render("密钥可从网站账号安全设置中获取")
	if m.addErr != "" {
		hint = styleErr.Render("✗ " + m.addErr)
	}

	parts := []string{
		styleTitle.Render("添加账号"),
		"",
		fieldLabel("标签", m.addFocus == addFieldLabel) + styleMuted.Render("  例如 GitHub:alice 或 公司VPN"),
		m.addInputs[0].View(),
		"",
		fieldLabel("密钥（Base32）", m.addFocus == addFieldSecret),
		m.addInputs[1].View(),
		"",
		fieldLabel("位数", m.addFocus == addFieldDigits) + toggle(fmt.Sprintf("%d 位", m.addDigits), m.addFocus == addFieldDigits),
		"",
		fieldLabel("周期（秒）", m.addFocus == addFieldPeriod),
		m.addInputs[2].View(),
		"",
		fieldLabel("算法", m.addFocus == addFieldAlgo) + toggle(algos[m.addAlgo], m.addFocus == addFieldAlgo),
		"",
		hint,
		"",
		styleMuted.Render("Tab/↑↓ 切换字段 · ←→/空格 切换选项 · Enter 保存 · Esc 取消"),
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, styleCard.Render(strings.Join(parts, "\n")))
}

func (m model) renameView() string {
	m.renameInput.Width = clampInt(m.width-22, 18, 44)
	hint := styleMuted.Render("输入新的标签名，Enter 保存")
	if m.renameErr != "" {
		hint = styleErr.Render("✗ " + m.renameErr)
	}
	parts := []string{
		styleTitle.Render("重命名标签"),
		"",
		styleMuted.Render("原标签：") + styleText.Render(m.renameTarget),
		"",
		fieldLabel("新标签", true),
		m.renameInput.View(),
		"",
		hint,
		"",
		styleMuted.Render("Enter 保存") + "   " + styleMuted.Render("Esc 取消"),
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, styleCard.Render(strings.Join(parts, "\n")))
}

func (m model) importView() string {
	m.pathInput.Width = clampInt(m.width-22, 18, 64)
	hint := styleMuted.Render("支持相对路径、绝对路径或直接粘贴 URI")
	if m.pathErr != "" {
		hint = styleErr.Render("✗ " + m.pathErr)
	}
	parts := []string{
		styleTitle.Render("导入账号"),
		"",
		styleMuted.Render("支持以下来源："),
		styleText.Render("  · Aegis 导出的纯文本 txt（每行一个 otpauth:// 链接）"),
		styleText.Render("  · 谷歌身份验证器导出的二维码截图（PNG / JPG / GIF）"),
		styleText.Render("  · otpauth:// 或 otpauth-migration:// 链接"),
		"",
		fieldLabel("文件路径或链接", true),
		m.pathInput.View(),
		"",
		hint,
		"",
		styleMuted.Render("Enter 开始导入") + "   " + styleMuted.Render("Esc 取消"),
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, styleCard.Render(strings.Join(parts, "\n")))
}

func (m model) exportView() string {
	m.pathInput.Width = clampInt(m.width-22, 18, 64)
	hint := styleMuted.Render("默认保存到账号库所在目录，可自行修改")
	if m.pathErr != "" {
		hint = styleErr.Render("✗ " + m.pathErr)
	}
	parts := []string{
		styleWarn.Render("导出账号（明文）"),
		"",
		styleText.Render("将把所有账号导出为 otpauth:// 文本文件。"),
		styleText.Render("导出文件包含明文密钥，使用完毕后请立即删除。"),
		"",
		fieldLabel("导出文件路径", true),
		m.pathInput.View(),
		"",
		hint,
		"",
		styleMuted.Render("Enter 导出") + "   " + styleMuted.Render("Esc 取消"),
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, styleCard.Render(strings.Join(parts, "\n")))
}

func (m model) confirmView() string {
	parts := []string{
		styleErr.Render("删除账号"),
		"",
		styleText.Render("确定要删除以下账号吗？"),
		"",
		styleBold.Render("  " + m.deleteTarget),
		"",
		styleMuted.Render("删除后无法恢复（除非你有备份）。"),
		"",
		styleKey.Render("y / Enter") + styleText.Render(" 确认删除") + "      " + styleKey.Render("n / Esc") + styleText.Render(" 取消"),
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, styleCard.Render(strings.Join(parts, "\n")))
}

func (m model) resultView() string {
	innerW := clampInt(m.width-16, 28, 68)

	var lines []string
	lines = append(lines, styleTitle.Render(m.resultTitle), "")

	avail := m.height - 10
	if avail < 3 {
		avail = 3
	}
	start := m.resultScroll
	if start > len(m.resultLines)-1 {
		start = maxInt(0, len(m.resultLines)-1)
	}
	end := start + avail
	if end > len(m.resultLines) {
		end = len(m.resultLines)
	}
	for _, l := range m.resultLines[start:end] {
		text := ansi.Truncate(l, innerW, "…")
		switch {
		case strings.HasPrefix(l, "  + "):
			lines = append(lines, styleOK.Render(text))
		case strings.HasPrefix(l, "  · "):
			lines = append(lines, styleMuted.Render(text))
		default:
			lines = append(lines, styleText.Render(text))
		}
	}
	if len(m.resultLines) > avail {
		lines = append(lines, styleMuted.Render(fmt.Sprintf("— 第 %d–%d 行 / 共 %d 行，↑↓ 滚动 —", start+1, end, len(m.resultLines))))
	}
	lines = append(lines, "", styleMuted.Render("Enter / Esc 返回"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, styleCard.Render(strings.Join(lines, "\n")))
}

// ---------------------------------------------------------------------------
// QR code / help
// ---------------------------------------------------------------------------

// renderQRLines renders text as a QR code using upper-half blocks. Every cell
// carries explicit 256-color foreground and background values (black / white)
// so the code scans correctly on both dark and light terminal themes.
func renderQRLines(text string, quiet int) []string {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return nil
	}
	size := code.Size + quiet*2
	black := func(x, y int) bool {
		if x < quiet || y < quiet || x >= quiet+code.Size || y >= quiet+code.Size {
			return false
		}
		return code.Black(x-quiet, y-quiet)
	}

	lines := make([]string, 0, (size+1)/2)
	for y := 0; y < size; y += 2 {
		var b strings.Builder
		for x := 0; x < size; x++ {
			fg, bg := 231, 231 // white
			if black(x, y) {
				fg = 16 // black
			}
			if y+1 < size && black(x, y+1) {
				bg = 16
			}
			fmt.Fprintf(&b, "\x1b[38;5;%d;48;5;%dm▀", fg, bg)
		}
		b.WriteString("\x1b[0m")
		lines = append(lines, b.String())
	}
	return lines
}

func (m model) qrView() string {
	title := styleTitle.Render("二维码") + "  " + styleText.Render(m.qrLabel)
	footer := styleMuted.Render("Esc / Enter 返回")

	// Prefer the roomy layout with a standard 4-module quiet zone; fall back to
	// smaller quiet zones and then to a borderless layout if space is tight.
	var lines []string
	layout := ""
	lineWidth := func(ls []string) int {
		w := 0
		for _, l := range ls {
			if lw := lipgloss.Width(l); lw > w {
				w = lw
			}
		}
		return w
	}
	for _, compact := range []bool{false, true} {
		for quiet := 4; quiet >= 1; quiet-- {
			ls := renderQRLines(m.qrURI, quiet)
			if len(ls) == 0 {
				break
			}
			w := lineWidth(ls)
			h := len(ls) + 4 // title + blank + footer + spare line
			if compact {
				h = len(ls) + 2
			}
			if m.width >= w && m.height >= h {
				lines = ls
				if compact {
					layout = "compact"
				} else {
					layout = "full"
				}
				break
			}
		}
		if lines != nil {
			break
		}
	}

	if lines == nil {
		ls := renderQRLines(m.qrURI, 1)
		w := lineWidth(ls)
		needH := len(ls) + 2
		msg := strings.Join([]string{
			styleWarn.Render("终端窗口太小，无法完整显示二维码"),
			"",
			styleText.Render(fmt.Sprintf("需要至少 %d 列 × %d 行，当前 %d × %d。", w, needH, m.width, m.height)),
			styleMuted.Render("请放大窗口，或按 Esc 返回后使用命令行："),
			styleKey.Render(fmt.Sprintf(".\\mfa.exe qr \"%s\" --big", m.qrLabel)),
			"",
			footer,
		}, "\n")
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, msg)
	}

	var body string
	if layout == "full" {
		body = title + "\n\n" + strings.Join(lines, "\n") + "\n\n" + footer
	} else {
		body = title + "\n" + strings.Join(lines, "\n") + "\n" + footer
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, body)
}

func (m model) helpView() string {
	rows := [][2]string{
		{"↑ / ↓ 或 k / j", "移动选择"},
		{"PgUp / PgDn", "翻页"},
		{"Home / End 或 g / G", "跳到第一个 / 最后一个"},
		{"Enter", "复制选中账号的当前验证码到剪贴板"},
		{"/", "搜索筛选账号（Enter 确认，Esc 清除）"},
		{"a", "手动添加账号"},
		{"i", "导入 Aegis txt / 谷歌二维码图片 / URI"},
		{"e", "导出全部账号为明文 txt"},
		{"r", "重命名选中账号"},
		{"d", "删除选中账号（需要确认）"},
		{"v", "显示选中账号的二维码"},
		{"l", "锁定账号库（返回密码界面）"},
		{"?", "显示本帮助"},
		{"q / Ctrl+C", "退出程序"},
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render("按键说明"))
	b.WriteString("\n\n")
	keyStyle := lipgloss.NewStyle().Width(22)
	for _, r := range rows {
		b.WriteString(keyStyle.Render(styleKey.Render(r[0])))
		b.WriteString(styleText.Render(r[1]))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	dbLine := ansi.Truncate(m.dbPath, maxInt(20, m.width-16), "…")
	b.WriteString(styleMuted.Render("数据库：") + styleText.Render(dbLine) + "\n\n")
	b.WriteString(styleMuted.Render("按任意键返回"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, styleBox.Render(strings.TrimRight(b.String(), "\n")))
}
