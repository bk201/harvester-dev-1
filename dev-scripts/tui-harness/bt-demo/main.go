// bt-demo: a throwaway Bubble Tea v2 demo shaped like the Harvester
// installer, for checking rendering on a real console (tty1 / serial).
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// ---------- theme: ANSI 16 colours only ----------

var (
	border     = lipgloss.NormalBorder()
	cTitle     = lipgloss.BrightCyan
	cAccentBg  = lipgloss.Blue
	cAccentFg  = lipgloss.BrightWhite
	cDim       = lipgloss.BrightBlack
	cErr       = lipgloss.BrightRed
	cOK        = lipgloss.BrightGreen
	cWarn      = lipgloss.BrightYellow
	sTitle     = lipgloss.NewStyle().Foreground(cTitle)
	sSel       = lipgloss.NewStyle().Background(cAccentBg).Foreground(cAccentFg)
	sDim       = lipgloss.NewStyle().Foreground(cDim)
	sErr       = lipgloss.NewStyle().Foreground(cErr)
	sOK        = lipgloss.NewStyle().Foreground(cOK)
	sWarn      = lipgloss.NewStyle().Foreground(cWarn)
	sLabel     = lipgloss.NewStyle().Width(16)
	sLabelFoc  = sLabel.Foreground(cTitle)
	sKey       = lipgloss.NewStyle().Foreground(cWarn)
	sButton    = lipgloss.NewStyle().Padding(0, 2).Border(lipgloss.NormalBorder())
	sButtonFoc = sButton.Background(cAccentBg).Foreground(cAccentFg).BorderForeground(cTitle)
)

func box(title, body string, width int) string {
	st := lipgloss.NewStyle().Border(border).BorderForeground(cTitle).Padding(0, 1).Width(width)
	return st.Render(sTitle.Render(title) + "\n\n" + body)
}

// ---------- pages ----------

type page int

const (
	pgTerm page = iota
	pgMode
	pgNetwork
	pgDisks
	pgPassword
	pgConfirm
	pgInstall
	pgDashboard
)

var pageNames = []string{"Terminal", "Mode", "Network", "Disks", "Password", "Confirm", "Install", "Dashboard"}

type tickMsg struct{}

type disk struct {
	dev, size, model string
}

type model struct {
	w, h    int
	profile string
	page    page
	keys    []string

	// mode
	modes   []string
	modeIdx int

	// network
	netFocus int // 0 hostname, 1 nic, 2 vlan, 3 method, 4 ip
	hostname textinput.Model
	vlan     textinput.Model
	ip       textinput.Model
	nics     []string
	nicIdx   int
	nicOpen  bool
	dhcp     bool
	netErr   string

	// disks
	disks   []disk
	diskIdx int
	diskSel map[int]bool
	diskErr string

	// password
	pwFocus int
	pw1     textinput.Model
	pw2     textinput.Model
	pwErr   string

	// confirm
	yes bool

	// install
	spin    spinner.Model
	prog    progress.Model
	pct     float64
	logs    []string
	vp      viewport.Model
	done    bool
	started bool

	// dashboard
	tbl table.Model
}

func newInput(ph string, w int) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = ph
	ti.Prompt = ""
	ti.SetWidth(w)
	return ti
}

func initialModel() model {
	m := model{
		profile: "(waiting for detection)",
		modes: []string{
			"Create a new Harvester cluster",
			"Join an existing Harvester cluster",
			"Install Harvester binaries only",
		},
		nics: []string{"eno1     up    10 Gbps", "eno2     up    10 Gbps", "eno3     down  1 Gbps", "enp65s0  up    25 Gbps"},
		dhcp: true,
		disks: []disk{
			{"/dev/sda", "480 GiB", "SAMSUNG MZ7LH480"},
			{"/dev/sdb", "3.5 TiB", "INTEL SSDPE2KX040"},
			{"/dev/nvme0n1", "1.7 TiB", "KIOXIA KCD6XLUL1T92"},
			{"/dev/nvme1n1", "1.7 TiB", "KIOXIA KCD6XLUL1T92"},
		},
		diskSel: map[int]bool{0: true},
		yes:     true,
	}
	m.hostname = newInput("node-1", 30)
	m.hostname.Focus()
	m.vlan = newInput("1-4094, empty for none", 30)
	m.ip = newInput("192.168.1.10/24", 30)
	m.pw1 = newInput("", 30)
	m.pw1.EchoMode = textinput.EchoPassword
	m.pw1.EchoCharacter = '*'
	m.pw2 = newInput("", 30)
	m.pw2.EchoMode = textinput.EchoPassword
	m.pw2.EchoCharacter = '*'

	m.spin = spinner.New(spinner.WithSpinner(spinner.Line))
	m.spin.Style = lipgloss.NewStyle().Foreground(cWarn)
	m.prog = progress.New(progress.WithWidth(50), progress.WithFillCharacters('█', '░'), progress.WithColors(lipgloss.Blue), progress.WithoutPercentage())
	m.vp = viewport.New(viewport.WithWidth(70), viewport.WithHeight(8))

	cols := []table.Column{{Title: "Node", Width: 12}, {Title: "Role", Width: 14}, {Title: "Status", Width: 10}, {Title: "IP", Width: 16}}
	rows := []table.Row{
		{"node-1", "management", "Ready", "192.168.1.11"},
		{"node-2", "management", "Ready", "192.168.1.12"},
		{"node-3", "management", "NotReady", "192.168.1.13"},
		{"node-4", "worker", "Ready", "192.168.1.14"},
	}
	m.tbl = table.New(table.WithColumns(cols), table.WithRows(rows), table.WithWidth(60), table.WithFocused(true))
	st := table.DefaultStyles()
	st.Header = st.Header.BorderStyle(border).BorderForeground(cDim).BorderBottom(true).Bold(false).Foreground(cTitle)
	st.Selected = sSel
	m.tbl.SetStyles(st)
	m.tbl.SetHeight(7)
	return m
}

func (m model) Init() tea.Cmd { return nil }

func tick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

var fakeLog = []string{
	"Loading images. This may take a few minutes...",
	"Partitioning /dev/sda (GPT)",
	"Creating COS_GRUB partition",
	"Creating COS_OEM partition",
	"Creating COS_RECOVERY partition",
	"Creating COS_STATE partition",
	"Creating COS_PERSISTENT partition",
	"Formatting partitions",
	"Copying active image (1/4)",
	"Copying active image (2/4)",
	"Copying active image (3/4)",
	"Copying active image (4/4)",
	"Installing GRUB",
	"Writing /oem/90_custom.yaml",
	"Preloading container images",
	"Unmounting filesystems",
	"Installation completed",
}

func (m model) setPage(p page) (model, tea.Cmd) {
	m.page = p
	m.hostname.Blur()
	m.vlan.Blur()
	m.ip.Blur()
	m.pw1.Blur()
	m.pw2.Blur()
	switch p {
	case pgNetwork:
		return m, m.focusNet()
	case pgPassword:
		if m.pwFocus == 0 {
			return m, m.pw1.Focus()
		}
		return m, m.pw2.Focus()
	case pgInstall:
		if !m.started {
			m.started = true
			return m, tea.Batch(m.spin.Tick, tick())
		}
	}
	return m, nil
}

func (m *model) focusNet() tea.Cmd {
	m.hostname.Blur()
	m.vlan.Blur()
	m.ip.Blur()
	switch m.netFocus {
	case 0:
		return m.hostname.Focus()
	case 2:
		return m.vlan.Focus()
	case 4:
		return m.ip.Focus()
	}
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case tea.ColorProfileMsg:
		m.profile = msg.Profile.String()
		return m, nil
	case spinner.TickMsg:
		if m.done {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case tickMsg:
		if m.done {
			return m, nil
		}
		m.pct += 0.012
		n := int(m.pct * float64(len(fakeLog)))
		for len(m.logs) < n && len(m.logs) < len(fakeLog) {
			m.logs = append(m.logs, time.Now().Format("15:04:05")+" "+fakeLog[len(m.logs)])
		}
		m.vp.SetContent(strings.Join(m.logs, "\n"))
		m.vp.GotoBottom()
		if m.pct >= 1 {
			m.pct, m.done = 1, true
			return m, nil
		}
		return m, tick()
	case tea.KeyPressMsg:
		k := msg.String()
		m.keys = append(m.keys, fmt.Sprintf("%q", k))
		if len(m.keys) > 8 {
			m.keys = m.keys[len(m.keys)-8:]
		}
		if k == "ctrl+c" {
			return m, tea.Quit
		}
		return m.handleKey(msg, k)
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyPressMsg, k string) (tea.Model, tea.Cmd) {
	back := func() (tea.Model, tea.Cmd) {
		if m.page > 0 {
			return m.setPage(m.page - 1)
		}
		return m, nil
	}
	next := func() (tea.Model, tea.Cmd) { return m.setPage(m.page + 1) }

	switch m.page {
	case pgTerm:
		switch k {
		case "enter":
			return next()
		case "q", "esc":
			return m, tea.Quit
		}
	case pgMode:
		switch k {
		case "up":
			m.modeIdx = (m.modeIdx + len(m.modes) - 1) % len(m.modes)
		case "down":
			m.modeIdx = (m.modeIdx + 1) % len(m.modes)
		case "enter":
			return next()
		case "esc":
			return back()
		}
	case pgNetwork:
		return m.updateNetwork(msg, k)
	case pgDisks:
		switch k {
		case "up":
			m.diskIdx = (m.diskIdx + len(m.disks) - 1) % len(m.disks)
		case "down":
			m.diskIdx = (m.diskIdx + 1) % len(m.disks)
		case "space":
			m.diskSel[m.diskIdx] = !m.diskSel[m.diskIdx]
			m.diskErr = ""
		case "enter":
			for _, v := range m.diskSel {
				if v {
					return next()
				}
			}
			m.diskErr = "Select at least one disk."
		case "esc":
			return back()
		}
	case pgPassword:
		switch k {
		case "esc":
			return back()
		case "up", "down", "tab", "shift+tab":
			m.pwFocus = 1 - m.pwFocus
			return m.setPage(pgPassword)
		case "enter":
			if m.pwFocus == 0 {
				m.pwFocus = 1
				return m.setPage(pgPassword)
			}
			switch {
			case m.pw1.Value() == "":
				m.pwErr = "Password must not be empty."
			case m.pw1.Value() != m.pw2.Value():
				m.pwErr = "Passwords do not match."
			default:
				m.pwErr = ""
				return next()
			}
			return m, nil
		}
		var cmd tea.Cmd
		if m.pwFocus == 0 {
			m.pw1, cmd = m.pw1.Update(msg)
		} else {
			m.pw2, cmd = m.pw2.Update(msg)
		}
		return m, cmd
	case pgConfirm:
		switch k {
		case "left", "right", "tab":
			m.yes = !m.yes
		case "enter":
			if m.yes {
				return next()
			}
			return back()
		case "esc":
			return back()
		}
	case pgInstall:
		switch k {
		case "up", "down", "pgup", "pgdown":
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			return m, cmd
		case "enter":
			if m.done {
				return next()
			}
		case "esc":
			return back()
		}
	case pgDashboard:
		switch k {
		case "f12", "q":
			return m, tea.Quit
		case "esc":
			return back()
		}
		var cmd tea.Cmd
		m.tbl, cmd = m.tbl.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) updateNetwork(msg tea.KeyPressMsg, k string) (tea.Model, tea.Cmd) {
	nFields := 4
	if !m.dhcp {
		nFields = 5
	}
	if m.nicOpen {
		switch k {
		case "up":
			m.nicIdx = (m.nicIdx + len(m.nics) - 1) % len(m.nics)
		case "down":
			m.nicIdx = (m.nicIdx + 1) % len(m.nics)
		case "enter", "tab", "esc":
			m.nicOpen = false
		}
		return m, nil
	}
	switch k {
	case "esc":
		return m.setPage(m.page - 1)
	case "up", "shift+tab":
		if m.netFocus > 0 {
			m.netFocus--
		}
		return m, m.focusNet()
	case "down", "enter":
		if k == "enter" && m.netFocus == nFields-1 {
			if m.hostname.Value() == "" {
				m.netErr = "Hostname is required."
				m.netFocus = 0
				return m, m.focusNet()
			}
			m.netErr = ""
			return m.setPage(m.page + 1)
		}
		if m.netFocus < nFields-1 {
			m.netFocus++
		}
		return m, m.focusNet()
	case "tab":
		if m.netFocus == 1 {
			m.nicOpen = true
			return m, nil
		}
	case "left", "right", "space":
		if m.netFocus == 3 {
			m.dhcp = !m.dhcp
			return m, nil
		}
	}
	var cmd tea.Cmd
	switch m.netFocus {
	case 0:
		m.hostname, cmd = m.hostname.Update(msg)
	case 2:
		m.vlan, cmd = m.vlan.Update(msg)
		if v := m.vlan.Value(); v != "" && strings.Trim(v, "0123456789") != "" {
			m.netErr = "VLAN ID must be a number in 1-4094."
		} else {
			m.netErr = ""
		}
	case 4:
		m.ip, cmd = m.ip.Update(msg)
	}
	return m, cmd
}

// ---------- views ----------

func (m model) View() tea.View {
	w := 72
	if m.w > 0 && m.w-4 < w {
		w = m.w - 4
	}
	var body, title, hints string
	switch m.page {
	case pgTerm:
		title, body, hints = m.viewTerm()
	case pgMode:
		title, hints = "Choose installation mode", "↑/↓ select · Enter next · Esc back"
		var b strings.Builder
		for i, s := range m.modes {
			if i == m.modeIdx {
				b.WriteString(sSel.Render(" > "+s+" ") + "\n")
			} else {
				b.WriteString("   " + s + "\n")
			}
		}
		body = b.String()
	case pgNetwork:
		title, body, hints = m.viewNetwork()
	case pgDisks:
		title, hints = "Choose installation disks", "↑/↓ move · Space toggle · Enter next · Esc back"
		var b strings.Builder
		b.WriteString(sDim.Render("      DEVICE        SIZE      MODEL") + "\n")
		for i, d := range m.disks {
			mark := "[ ]"
			if m.diskSel[i] {
				mark = "[x]"
			}
			line := fmt.Sprintf(" %s %-13s %-9s %s ", mark, d.dev, d.size, d.model)
			if i == m.diskIdx {
				line = sSel.Render(line)
			}
			b.WriteString(line + "\n")
		}
		if m.diskErr != "" {
			b.WriteString("\n" + sErr.Render(m.diskErr))
		}
		body = b.String()
	case pgPassword:
		title, hints = "Configure the password", "Tab/↑/↓ switch · Enter next · Esc back"
		l1, l2 := sLabel, sLabel
		if m.pwFocus == 0 {
			l1 = sLabelFoc
		} else {
			l2 = sLabelFoc
		}
		body = l1.Render("Password") + m.pw1.View() + "\n" + l2.Render("Confirm") + m.pw2.View() + "\n"
		if m.pwErr != "" {
			body += "\n" + sErr.Render(m.pwErr)
		} else {
			body += "\n" + sDim.Render("Used for the rancher user on every node.")
		}
	case pgConfirm:
		title, hints = "Confirm installation options", "←/→ choose · Enter confirm · Esc back"
		var disks []string
		for i, d := range m.disks {
			if m.diskSel[i] {
				disks = append(disks, d.dev)
			}
		}
		method := "DHCP"
		if !m.dhcp {
			method = "static " + m.ip.Value()
		}
		host := m.hostname.Value()
		if host == "" {
			host = "(empty)"
		}
		summary := fmt.Sprintf("%s %s\n%s %s\n%s %s\n%s %s\n%s %s",
			sLabel.Render("Mode"), m.modes[m.modeIdx],
			sLabel.Render("Hostname"), host,
			sLabel.Render("Management NIC"), strings.Fields(m.nics[m.nicIdx])[0],
			sLabel.Render("IP"), method,
			sLabel.Render("Disks"), strings.Join(disks, ", "))
		yes, no := sButton, sButtonFoc
		if m.yes {
			yes, no = sButtonFoc, sButton
		}
		body = summary + "\n\n" + sWarn.Render("All data on the selected disks will be destroyed.") + "\n\n" +
			lipgloss.JoinHorizontal(lipgloss.Top, yes.Render("Yes"), "  ", no.Render("No"))
	case pgInstall:
		title = "Installing Harvester"
		status := m.spin.View() + " Installing..."
		hints = "↑/↓ scroll log · Esc back"
		if m.done {
			status = sOK.Render("Installation completed. The system will reboot in 10 seconds.")
			hints = "Enter dashboard · Esc back"
		}
		pw := w - 14
		if pw > 56 {
			pw = 56
		}
		m.prog.SetWidth(pw)
		m.vp.SetWidth(w - 6)
		body = status + "\n\n" + m.prog.ViewAs(m.pct) + fmt.Sprintf(" %3.0f%%", m.pct*100) + "\n\n" +
			lipgloss.NewStyle().Border(border).BorderForeground(cDim).Render(m.vp.View())
	case pgDashboard:
		title, hints = "Harvester v1.8.0", "↑/↓ select · F12 exit to shell (q also quits) · Esc back"
		mgmt := sLabel.Render("Management URL") + sOK.Render("https://192.168.1.100")
		stat := sLabel.Render("Current status") + sOK.Render("Ready") + "   " + sLabel.Render("Node") + sErr.Render("1 NotReady")
		body = mgmt + "\n" + stat + "\n\n" + m.tbl.View()
	}

	header := m.viewSteps()
	footer := m.viewHints(hints)
	content := lipgloss.JoinVertical(lipgloss.Left, header, box(title, body, w), footer)
	if m.w > 0 && m.h > 0 {
		content = lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, content)
	}
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

func (m model) viewSteps() string {
	var parts []string
	for i, n := range pageNames {
		switch {
		case page(i) == m.page:
			parts = append(parts, sSel.Render(" "+n+" "))
		case page(i) < m.page:
			parts = append(parts, sOK.Render(n))
		default:
			parts = append(parts, sDim.Render(n))
		}
	}
	return strings.Join(parts, sDim.Render(" > "))
}

func (m model) viewHints(h string) string {
	return sDim.Render(h) + "   " + sKey.Render("Ctrl+C") + sDim.Render(" quit")
}

func (m model) viewTerm() (string, string, string) {
	var b strings.Builder
	colorterm := os.Getenv("COLORTERM")
	if colorterm == "" {
		colorterm = "(unset)"
	}
	b.WriteString(fmt.Sprintf("TERM=%s  COLORTERM=%s  size=%dx%d  profile=%s\n\n",
		os.Getenv("TERM"), colorterm, m.w, m.h, sWarn.Render(m.profile)))

	names := []string{"blk", "red", "grn", "yel", "blu", "mag", "cyn", "wht"}
	b.WriteString("fg      ")
	for i, n := range names {
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(i)).Render(n) + " ")
	}
	b.WriteString("\nfg 8-15 ")
	for i, n := range names {
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(i+8)).Render(n) + " ")
	}
	b.WriteString("\nbg      ")
	for i, n := range names {
		fg := lipgloss.White
		if i == 7 {
			fg = lipgloss.Black
		}
		b.WriteString(lipgloss.NewStyle().Background(lipgloss.ANSIColor(i)).Foreground(fg).Render(n) + " ")
	}
	b.WriteString("\nbg 8-15 ")
	for i, n := range names {
		b.WriteString(lipgloss.NewStyle().Background(lipgloss.ANSIColor(i+8)).Foreground(lipgloss.Black).Render(n) + " ")
	}
	b.WriteString("\nhex(t)  ")
	for _, hx := range []string{"#334455", "#0000c0", "#ff8800", "#5f87af"} {
		b.WriteString(lipgloss.NewStyle().Background(lipgloss.Color(hx)).Foreground(lipgloss.BrightWhite).Render(hx) + " ")
	}
	b.WriteString("\nattrs   " + lipgloss.NewStyle().Bold(true).Render("bold") + " " +
		lipgloss.NewStyle().Underline(true).Render("underline") + " " +
		lipgloss.NewStyle().Reverse(true).Render("reverse") + " " +
		lipgloss.NewStyle().Faint(true).Render("faint") + " " +
		lipgloss.NewStyle().Italic(true).Render("italic"))
	b.WriteString("\n\nglyphs  single ─│┌┐└┘├┤┬┴┼  double ═║╔╗╚╝  round ╭╮╰╯\n")
	b.WriteString("        blocks ░▒▓█▄▀  arrows ↑↓←→  marks ▶ ● ✓ ✗ … •\n")
	b.WriteString("\nlast keys: " + strings.Join(m.keys, " "))
	return "Terminal check", b.String(), "press keys to test decoding · Enter start · q quit"
}

func (m model) viewNetwork() (string, string, string) {
	label := func(i int, s string) string {
		if m.netFocus == i {
			return sLabelFoc.Render(s)
		}
		return sLabel.Render(s)
	}
	var b strings.Builder
	b.WriteString(label(0, "Hostname") + m.hostname.View() + "\n")
	nic := "[ " + m.nics[m.nicIdx] + " v ]"
	if m.netFocus == 1 {
		nic = sSel.Render(nic)
	}
	b.WriteString(label(1, "Management NIC") + nic + "\n")
	if m.nicOpen {
		var dd strings.Builder
		for i, n := range m.nics {
			line := " " + n + " "
			if i == m.nicIdx {
				line = sSel.Render(line)
			}
			dd.WriteString(line)
			if i < len(m.nics)-1 {
				dd.WriteString("\n")
			}
		}
		b.WriteString(lipgloss.NewStyle().MarginLeft(16).Border(border).BorderForeground(cTitle).Render(dd.String()) + "\n")
	}
	b.WriteString(label(2, "VLAN ID") + m.vlan.View() + "\n")
	dhcp, static := "( ) DHCP", "( ) Static"
	if m.dhcp {
		dhcp = "(*) DHCP"
	} else {
		static = "(*) Static"
	}
	if m.netFocus == 3 {
		if m.dhcp {
			dhcp = sSel.Render(dhcp)
		} else {
			static = sSel.Render(static)
		}
	}
	b.WriteString(label(3, "IPv4 method") + dhcp + "   " + static + "\n")
	if !m.dhcp {
		b.WriteString(label(4, "IPv4 address") + m.ip.View() + "\n")
	}
	if m.netErr != "" {
		b.WriteString("\n" + sErr.Render(m.netErr))
	} else {
		b.WriteString("\n" + sDim.Render("Tab on Management NIC opens the list."))
	}
	return "Configure management network", b.String(), "↑/↓ field · Tab list · ←/→ method · Enter next · Esc back"
}

func main() {
	prof := flag.String("profile", "auto", "colour profile: auto, ascii, ansi, ansi256, truecolor")
	asciiBorder := flag.Bool("ascii", false, "use ASCII borders instead of box drawing")
	flag.Parse()
	if *asciiBorder {
		border = lipgloss.ASCIIBorder()
		sButton = sButton.Border(border)
		sButtonFoc = sButtonFoc.Border(border)
	}
	var opts []tea.ProgramOption
	switch *prof {
	case "auto":
	case "ascii":
		opts = append(opts, tea.WithColorProfile(colorprofile.Ascii))
	case "ansi":
		opts = append(opts, tea.WithColorProfile(colorprofile.ANSI))
	case "ansi256":
		opts = append(opts, tea.WithColorProfile(colorprofile.ANSI256))
	case "truecolor":
		opts = append(opts, tea.WithColorProfile(colorprofile.TrueColor))
	default:
		fmt.Fprintln(os.Stderr, "unknown -profile", *prof)
		os.Exit(2)
	}
	_, err := tea.NewProgram(initialModel(), opts...).Run()
	// The Linux console has no alternate screen: clear the last frame.
	fmt.Print("\x1b[m\x1b[H\x1b[2J")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
