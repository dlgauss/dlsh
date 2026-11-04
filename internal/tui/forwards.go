package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/executor"
	"github.com/dlgauss/dlsh/internal/tunnel"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const forwardPollInterval = time.Second

type forwardMode int

const (
	forwardModeList forwardMode = iota
	forwardModePickHost
	forwardModeForm
	forwardModeConfirmDelete
)

const (
	forwardFieldSpec = iota
	forwardFieldLabel
	forwardFieldCount
)

type forwardRow struct {
	fwd    db.PortForward
	host   db.Host
	status tunnel.Status
}

// ForwardModel is the Forwards tab: every saved forward across all hosts.
type ForwardModel struct {
	store      *db.Store
	tunnels    *tunnel.Manager
	rows       []forwardRow
	hosts      []db.Host
	filterHost int64
	cursor     int
	selectID   int64
	mode       forwardMode
	picker     textinput.Model
	pickCursor int
	formHost   db.Host
	editing    *db.PortForward
	inputs     [forwardFieldCount]textinput.Model
	focused    int
	pollGen    int
	err        error
	width      int
	height     int
}

type forwardBackMsg struct{}
type switchToForwardsMsg struct{}
type forwardPollMsg struct{ gen int }
type forwardsLoadedMsg struct {
	rows  []forwardRow
	hosts []db.Host
	err   error
}
type forwardActionDoneMsg struct {
	selectID int64
	err      error
}

func NewForwardModel(store *db.Store, tunnels *tunnel.Manager, width, height int) ForwardModel {
	picker := textinput.New()
	picker.Placeholder = "type to filter hosts"

	var inputs [forwardFieldCount]textinput.Model
	inputs[forwardFieldSpec] = textinput.New()
	inputs[forwardFieldSpec].Placeholder = "7432 or 0.0.0.0:7432:127.0.0.1:7432"
	inputs[forwardFieldLabel] = textinput.New()
	inputs[forwardFieldLabel].Placeholder = "optional (defaults to the port)"

	return ForwardModel{
		store:   store,
		tunnels: tunnels,
		picker:  picker,
		inputs:  inputs,
		width:   width,
		height:  height,
	}
}

// activate prepares the tab for display and starts status polling. Bumping the
// generation retires the poll loop from any earlier visit.
func (m *ForwardModel) activate(filterHost int64) tea.Cmd {
	m.filterHost = filterHost
	m.mode = forwardModeList
	m.err = nil
	m.pollGen++
	return tea.Batch(m.load(), m.poll())
}

func (m ForwardModel) poll() tea.Cmd {
	gen := m.pollGen
	return tea.Tick(forwardPollInterval, func(time.Time) tea.Msg {
		return forwardPollMsg{gen: gen}
	})
}

func (m ForwardModel) load() tea.Cmd {
	return func() tea.Msg {
		hosts, err := m.store.ListHosts()
		if err != nil {
			return forwardsLoadedMsg{err: err}
		}
		fwds, err := m.store.ListAllForwards()
		if err != nil {
			return forwardsLoadedMsg{err: err}
		}

		byID := make(map[int64]db.Host, len(hosts))
		for _, h := range hosts {
			byID[h.ID] = h
		}
		rows := make([]forwardRow, 0, len(fwds))
		for _, f := range fwds {
			rows = append(rows, forwardRow{fwd: f, host: byID[f.HostID], status: m.tunnels.Status(f.ID)})
		}
		return forwardsLoadedMsg{rows: rows, hosts: hosts}
	}
}

func (m ForwardModel) visibleRows() []forwardRow {
	if m.filterHost == 0 {
		return m.rows
	}
	var rows []forwardRow
	for _, r := range m.rows {
		if r.fwd.HostID == m.filterHost {
			rows = append(rows, r)
		}
	}
	return rows
}

func (m ForwardModel) pickableHosts() []db.Host {
	query := strings.ToLower(strings.TrimSpace(m.picker.Value()))
	var hosts []db.Host
	for _, h := range m.hosts {
		if query == "" || strings.Contains(strings.ToLower(h.Name), query) ||
			strings.Contains(strings.ToLower(h.ShortName), query) ||
			strings.Contains(strings.ToLower(h.Hostname), query) {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

func (m ForwardModel) hostByID(id int64) (db.Host, bool) {
	for _, h := range m.hosts {
		if h.ID == id {
			return h, true
		}
	}
	return db.Host{}, false
}

func (m ForwardModel) Update(msg tea.Msg) (ForwardModel, tea.Cmd) {
	switch msg := msg.(type) {
	case forwardsLoadedMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.rows = msg.rows
		m.hosts = msg.hosts
		visible := m.visibleRows()
		if m.selectID != 0 {
			for i, r := range visible {
				if r.fwd.ID == m.selectID {
					m.cursor = i
					break
				}
			}
			m.selectID = 0
		}
		m.cursor = max(0, min(m.cursor, len(visible)-1))
		return m, nil

	case forwardPollMsg:
		if msg.gen != m.pollGen {
			return m, nil
		}
		return m, tea.Batch(m.load(), m.poll())

	case forwardActionDoneMsg:
		m.err = msg.err
		m.selectID = msg.selectID
		return m, m.load()

	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return m, func() tea.Msg { return QuitMsg{} }
		}
		switch m.mode {
		case forwardModePickHost:
			return m.updatePicker(msg)
		case forwardModeForm:
			return m.updateForm(msg)
		case forwardModeConfirmDelete:
			return m.updateConfirmDelete(msg)
		}
		return m.updateList(msg)
	}

	// Cursor blink and similar messages go to whichever input is active.
	var cmd tea.Cmd
	switch m.mode {
	case forwardModePickHost:
		m.picker, cmd = m.picker.Update(msg)
	case forwardModeForm:
		m.inputs[m.focused], cmd = m.inputs[m.focused].Update(msg)
	}
	return m, cmd
}

func (m ForwardModel) updateList(msg tea.KeyMsg) (ForwardModel, tea.Cmd) {
	m.err = nil
	visible := m.visibleRows()

	switch msg.String() {
	case "q":
		return m, func() tea.Msg { return QuitMsg{} }
	case "tab":
		return m, func() tea.Msg { return forwardBackMsg{} }
	case "esc":
		if m.filterHost != 0 {
			m.filterHost = 0
			return m, nil
		}
		return m, func() tea.Msg { return forwardBackMsg{} }
	case "j", "down":
		if m.cursor < len(visible)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "a":
		return m.beginAdd()
	}

	if m.cursor >= len(visible) {
		return m, nil
	}
	row := visible[m.cursor]

	switch msg.String() {
	case "enter":
		return m, m.toggle(row)
	case "e":
		return m.beginEdit(row)
	case "d":
		m.mode = forwardModeConfirmDelete
	}
	return m, nil
}

func (m ForwardModel) toggle(row forwardRow) tea.Cmd {
	tunnels := m.tunnels
	return func() tea.Msg {
		var err error
		if row.status.Running() {
			err = tunnels.Stop(row.fwd.ID)
		} else {
			err = tunnels.Start(tunnelSpec(row.host, row.fwd))
		}
		return forwardActionDoneMsg{selectID: row.fwd.ID, err: err}
	}
}

func (m ForwardModel) beginAdd() (ForwardModel, tea.Cmd) {
	if len(m.hosts) == 0 {
		m.err = fmt.Errorf("no hosts yet: add one in the Hosts tab first")
		return m, nil
	}
	if host, ok := m.hostByID(m.filterHost); ok {
		return m.openForm(host, nil)
	}
	if len(m.hosts) == 1 {
		return m.openForm(m.hosts[0], nil)
	}
	m.mode = forwardModePickHost
	m.pickCursor = 0
	m.picker.SetValue("")
	return m, m.picker.Focus()
}

func (m ForwardModel) beginEdit(row forwardRow) (ForwardModel, tea.Cmd) {
	fwd := row.fwd
	return m.openForm(row.host, &fwd)
}

func (m ForwardModel) openForm(host db.Host, editing *db.PortForward) (ForwardModel, tea.Cmd) {
	m.mode = forwardModeForm
	m.formHost = host
	m.editing = editing
	m.err = nil
	m.inputs[forwardFieldSpec].SetValue("")
	m.inputs[forwardFieldLabel].SetValue("")
	if editing != nil {
		m.inputs[forwardFieldSpec].SetValue(executor.FormatForwardSpec(*editing))
		m.inputs[forwardFieldLabel].SetValue(editing.Label)
	}
	m.inputs[forwardFieldLabel].Blur()
	m.focused = forwardFieldSpec
	return m, m.inputs[forwardFieldSpec].Focus()
}

func (m ForwardModel) updatePicker(msg tea.KeyMsg) (ForwardModel, tea.Cmd) {
	hosts := m.pickableHosts()
	switch msg.Type {
	case tea.KeyEsc:
		m.mode = forwardModeList
		m.picker.Blur()
		return m, nil
	case tea.KeyUp:
		if m.pickCursor > 0 {
			m.pickCursor--
		}
		return m, nil
	case tea.KeyDown:
		if m.pickCursor < len(hosts)-1 {
			m.pickCursor++
		}
		return m, nil
	case tea.KeyEnter:
		if m.pickCursor < len(hosts) {
			m.picker.Blur()
			return m.openForm(hosts[m.pickCursor], nil)
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.picker, cmd = m.picker.Update(msg)
	m.pickCursor = max(0, min(m.pickCursor, len(m.pickableHosts())-1))
	return m, cmd
}

func (m ForwardModel) updateForm(msg tea.KeyMsg) (ForwardModel, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.mode = forwardModeList
		m.err = nil
		m.inputs[m.focused].Blur()
		return m, nil
	case tea.KeyTab, tea.KeyShiftTab, tea.KeyUp, tea.KeyDown:
		m.inputs[m.focused].Blur()
		m.focused = (m.focused + 1) % forwardFieldCount
		return m, m.inputs[m.focused].Focus()
	case tea.KeyEnter:
		return m.saveForm()
	}

	var cmd tea.Cmd
	m.inputs[m.focused], cmd = m.inputs[m.focused].Update(msg)
	return m, cmd
}

// saveForm stores the forward and applies it right away: a new forward starts,
// and an edited one restarts if it was running.
func (m ForwardModel) saveForm() (ForwardModel, tea.Cmd) {
	fwd, err := executor.ParseForwardSpec(m.inputs[forwardFieldSpec].Value())
	if err != nil {
		m.err = err
		return m, nil
	}

	fwd.HostID = m.formHost.ID
	fwd.Label = strings.TrimSpace(m.inputs[forwardFieldLabel].Value())
	if fwd.Label == "" {
		fwd.Label = fmt.Sprintf("%d", fwd.LocalPort)
	}

	if m.editing != nil {
		fwd.ID = m.editing.ID
		err = m.store.UpdateForward(&fwd)
	} else {
		err = m.store.CreateForward(&fwd)
	}
	if err == nil {
		err = m.store.Save()
	}
	if err != nil {
		m.err = err
		return m, nil
	}

	editing := m.editing != nil
	host := m.formHost
	tunnels := m.tunnels
	m.mode = forwardModeList
	m.err = nil
	m.inputs[m.focused].Blur()
	return m, func() tea.Msg {
		if editing {
			return forwardActionDoneMsg{selectID: fwd.ID, err: applyTunnelChange(tunnels, host, fwd)}
		}
		return forwardActionDoneMsg{selectID: fwd.ID, err: tunnels.Start(tunnelSpec(host, fwd))}
	}
}

func (m ForwardModel) updateConfirmDelete(msg tea.KeyMsg) (ForwardModel, tea.Cmd) {
	m.mode = forwardModeList
	if s := msg.String(); s != "y" && s != "Y" {
		return m, nil
	}
	visible := m.visibleRows()
	if m.cursor >= len(visible) {
		return m, nil
	}
	id := visible[m.cursor].fwd.ID
	store := m.store
	tunnels := m.tunnels
	return m, func() tea.Msg {
		if err := tunnels.Stop(id); err != nil {
			return forwardActionDoneMsg{err: err}
		}
		if err := store.DeleteForward(id); err != nil {
			return forwardActionDoneMsg{err: err}
		}
		return forwardActionDoneMsg{err: store.Save()}
	}
}

func tunnelSpec(host db.Host, fwd db.PortForward) tunnel.Spec {
	return tunnel.Spec{
		ID:        fwd.ID,
		Args:      executor.TunnelArgs(host, fwd),
		ProbeAddr: executor.ProbeAddr(fwd),
	}
}

// applyTunnelChange restarts a running tunnel if its ssh arguments changed, so
// edits take effect without interrupting tunnels that are unaffected.
func applyTunnelChange(tunnels *tunnel.Manager, host db.Host, fwd db.PortForward) error {
	spec := tunnelSpec(host, fwd)
	st := tunnels.Status(fwd.ID)
	if !st.Running() || slices.Equal(st.Args, spec.Args) {
		return nil
	}
	if err := tunnels.Stop(fwd.ID); err != nil {
		return err
	}
	return tunnels.Start(spec)
}

func (m ForwardModel) View() string {
	switch m.mode {
	case forwardModePickHost:
		return m.viewPicker()
	case forwardModeForm:
		return m.viewForm()
	}
	return m.viewList()
}

func (m ForwardModel) viewList() string {
	var b strings.Builder
	b.WriteString(renderTabs(false))
	if host, ok := m.hostByID(m.filterHost); ok {
		b.WriteString(DimStyle.Render("  host: " + host.Name + " (esc shows all)"))
	}
	b.WriteString("\n\n")

	visible := m.visibleRows()
	if len(visible) == 0 {
		if len(m.hosts) == 0 {
			b.WriteString(DimStyle.Render("  No hosts yet. Press tab, then 'a' to add one.") + "\n")
		} else {
			b.WriteString(DimStyle.Render("  No port forwards. Press 'a' to add one.") + "\n")
		}
	} else {
		b.WriteString("  " + HeaderStyle.Render(fmt.Sprintf("%-11s", "STATUS")+m.formatColumns("LABEL", "LISTEN", "TARGET", "VIA")) + "\n")

		available := max(m.height-10, 3)
		start := 0
		if m.cursor >= available {
			start = m.cursor - available + 1
		}
		end := min(start+available, len(visible))
		for i := start; i < end; i++ {
			b.WriteString(m.renderRow(visible[i], i == m.cursor) + "\n")
		}
	}

	b.WriteString("\n")
	if m.mode == forwardModeConfirmDelete {
		b.WriteString(ErrorStyle.Render("  Delete this forward? (y/n)") + "\n")
	} else if m.err != nil {
		b.WriteString(ErrorStyle.Render("  "+m.err.Error()) + "\n")
	} else if m.cursor < len(visible) {
		b.WriteString(renderForwardDetail(visible[m.cursor]))
	}

	b.WriteString("\n")
	b.WriteString(HelpStyle.Render("  ") +
		HelpKeyStyle.Render("enter") + HelpStyle.Render(" start/stop  ") +
		HelpKeyStyle.Render("a") + HelpStyle.Render("dd  ") +
		HelpKeyStyle.Render("e") + HelpStyle.Render("dit  ") +
		HelpKeyStyle.Render("d") + HelpStyle.Render("el  ") +
		HelpKeyStyle.Render("tab") + HelpStyle.Render(" hosts  ") +
		HelpKeyStyle.Render("q") + HelpStyle.Render("uit"))
	b.WriteString("\n")
	return b.String()
}

// formatColumns lays out the columns after STATUS, dropping the less essential
// ones when narrow. The selected row's detail line still shows everything.
func (m ForwardModel) formatColumns(label, listen, target, via string) string {
	line := fmt.Sprintf(" %-12s", truncate(label, 12))
	if m.width == 0 || m.width >= 50 {
		line += fmt.Sprintf(" %-21s", truncate(listen, 21))
	}
	if m.width == 0 || m.width >= 72 {
		line += fmt.Sprintf(" %-21s", truncate(target, 21))
	}
	if m.width == 0 || m.width >= 90 {
		line += " " + truncate(via, 16)
	}
	return line
}

func (m ForwardModel) renderRow(row forwardRow, selected bool) string {
	listen := fmt.Sprintf("%s:%d", row.fwd.BindAddress, row.fwd.LocalPort)
	target := fmt.Sprintf("%s:%d", row.fwd.RemoteHost, row.fwd.RemotePort)
	status := fmt.Sprintf("%-11s", statusLabel(row.status))
	columns := m.formatColumns(row.fwd.Label, listen, target, row.host.Name)
	if selected {
		return SelectedStyle.Render(status + columns)
	}
	return "  " + statusStyle(row.status.State).Render(status) + columns
}

func statusLabel(st tunnel.Status) string {
	switch st.State {
	case tunnel.Up:
		return "● up"
	case tunnel.Connecting:
		return "◌ connect"
	case tunnel.Retrying:
		return "↻ retrying"
	case tunnel.Failed:
		return "✗ failed"
	}
	return "○ stopped"
}

func statusStyle(state tunnel.State) lipgloss.Style {
	switch state {
	case tunnel.Up:
		return SuccessStyle
	case tunnel.Connecting, tunnel.Retrying:
		return WarnStyle
	case tunnel.Failed:
		return ErrorStyle
	}
	return DimStyle
}

func renderForwardDetail(row forwardRow) string {
	var b strings.Builder
	st := row.status

	summary := fmt.Sprintf("%s:%d -> %s:%d via %s@%s", row.fwd.BindAddress, row.fwd.LocalPort, row.fwd.RemoteHost, row.fwd.RemotePort, row.host.Username, row.host.Hostname)
	if row.host.Port != 22 {
		summary += fmt.Sprintf(":%d", row.host.Port)
	}
	b.WriteString(DimStyle.Render("  "+summary) + "\n")

	switch st.State {
	case tunnel.Up:
		line := "up " + formatAge(time.Since(st.Since))
		if st.Reconnects > 0 {
			line += fmt.Sprintf(", reconnected %d×", st.Reconnects)
		}
		b.WriteString(SuccessStyle.Render("  "+line) + "\n")
	case tunnel.Retrying:
		wait := max(time.Until(st.NextRetry).Round(time.Second), 0)
		b.WriteString(WarnStyle.Render(fmt.Sprintf("  reconnecting in %s: %s", wait, st.Error)) + "\n")
	case tunnel.Failed:
		b.WriteString(ErrorStyle.Render("  "+st.Error) + "\n")
		if strings.Contains(st.Error, "Permission denied") {
			b.WriteString(DimStyle.Render("  Tunnels reconnect unattended, so they need a key that works without a prompt (no password, or ssh-agent).") + "\n")
		} else if strings.Contains(st.Error, "Host key verification failed") {
			b.WriteString(DimStyle.Render("  Connect to this host once from the Hosts tab to verify its host key.") + "\n")
		}
	}

	if executor.IsExposedBind(row.fwd.BindAddress) {
		b.WriteString(WarnStyle.Render("  Listening on all network interfaces") + "\n")
	}
	return b.String()
}

func formatAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd%dh", int(d.Hours())/24, int(d.Hours())%24)
}

func (m ForwardModel) viewPicker() string {
	var b strings.Builder
	b.WriteString(TitleStyle.Render("Add Forward: choose a host") + "\n\n")
	b.WriteString("  " + m.picker.View() + "\n\n")

	hosts := m.pickableHosts()
	if len(hosts) == 0 {
		b.WriteString(DimStyle.Render("  No matching hosts. Add new hosts in the Hosts tab.") + "\n")
	}
	available := max(m.height-8, 3)
	start := 0
	if m.pickCursor >= available {
		start = m.pickCursor - available + 1
	}
	for i := start; i < min(start+available, len(hosts)); i++ {
		line := fmt.Sprintf("%-25s %s@%s", truncate(hosts[i].Name, 25), hosts[i].Username, hosts[i].Hostname)
		if i == m.pickCursor {
			b.WriteString(SelectedStyle.Render(line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}

	b.WriteString("\n" + HelpStyle.Render("  type to filter  up/down select  enter choose  esc cancel") + "\n")
	return b.String()
}

func (m ForwardModel) viewForm() string {
	var b strings.Builder
	title := "Add Forward"
	action := "save and start"
	if m.editing != nil {
		title = "Edit Forward"
		action = "save"
	}
	b.WriteString(TitleStyle.Render(fmt.Sprintf("%s: %s", title, m.formHost.Name)) + "\n\n")

	labels := [forwardFieldCount]string{"Forward:", "Label:"}
	for i := range m.inputs {
		label := fmt.Sprintf("  %-10s", labels[i])
		if i == m.focused {
			b.WriteString(label + m.inputs[i].View() + "\n")
		} else {
			b.WriteString(DimStyle.Render(label) + m.inputs[i].View() + "\n")
		}
	}

	b.WriteString("\n")
	spec := m.inputs[forwardFieldSpec].Value()
	if fwd, err := executor.ParseForwardSpec(spec); err == nil {
		b.WriteString(SuccessStyle.Render(fmt.Sprintf("  %s:%d -> %s:%d", fwd.BindAddress, fwd.LocalPort, fwd.RemoteHost, fwd.RemotePort)) + "\n")
		if executor.IsExposedBind(fwd.BindAddress) {
			b.WriteString(WarnStyle.Render("  Reachable from other machines on every network interface") + "\n")
		}
	} else if strings.TrimSpace(spec) == "" {
		b.WriteString(DimStyle.Render("  Same syntax as ssh -L. A single port forwards that port on localhost.") + "\n")
	} else {
		b.WriteString(DimStyle.Render("  "+err.Error()) + "\n")
	}

	if m.err != nil {
		b.WriteString("\n" + ErrorStyle.Render("  "+m.err.Error()) + "\n")
	}
	b.WriteString("\n" + HelpStyle.Render("  enter "+action+"  tab next field  esc cancel") + "\n")
	return b.String()
}
