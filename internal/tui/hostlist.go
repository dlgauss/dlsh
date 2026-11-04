package tui

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/tunnel"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type HostListModel struct {
	hosts         []db.Host
	filtered      []db.Host
	cursor        int
	filterInput   textinput.Model
	filtering     bool
	tagFilter     []string
	allTags       []string
	store         *db.Store
	tunnels       *tunnel.Manager
	width         int
	height        int
	confirmDelete bool
	deleteTarget  int64
	showHelp      bool
	err           error
}

func NewHostListModel(store *db.Store, tunnels *tunnel.Manager, width, height int) HostListModel {
	fi := textinput.New()
	fi.Placeholder = "filter..."
	fi.CharLimit = 64

	return HostListModel{
		store:       store,
		tunnels:     tunnels,
		width:       width,
		height:      height,
		filterInput: fi,
	}
}

type hostsLoadedMsg struct {
	hosts []db.Host
	tags  []string
}

func (m HostListModel) Init() tea.Cmd {
	return func() tea.Msg {
		hosts, _ := m.store.ListHosts()
		tags, _ := m.store.AllTags()
		return hostsLoadedMsg{hosts: hosts, tags: tags}
	}
}

func (m HostListModel) Update(msg tea.Msg) (HostListModel, tea.Cmd) {
	switch msg := msg.(type) {
	case hostsLoadedMsg:
		m.hosts = msg.hosts
		m.allTags = msg.tags
		m.applyFilter()
		return m, nil

	case tea.KeyMsg:
		// Handle delete confirmation
		if m.confirmDelete {
			switch msg.String() {
			case "y", "Y":
				id := m.deleteTarget
				m.confirmDelete = false
				// The host's forwards are deleted with it, so end their tunnels first.
				if fwds, err := m.store.ListForwards(id); err == nil {
					for _, fwd := range fwds {
						m.tunnels.Stop(fwd.ID)
					}
				}
				m.store.DeleteHost(id)
				m.store.Save()
				syncSSHConfig(m.store)
				return m, m.Init()
			default:
				m.confirmDelete = false
				return m, nil
			}
		}

		// Handle filter mode
		if m.filtering {
			switch msg.Type {
			case tea.KeyEsc:
				m.filtering = false
				m.filterInput.SetValue("")
				m.filterInput.Blur()
				m.applyFilter()
				return m, nil
			case tea.KeyEnter:
				m.filtering = false
				m.filterInput.Blur()
				return m, nil
			default:
				var cmd tea.Cmd
				m.filterInput, cmd = m.filterInput.Update(msg)
				m.applyFilter()
				return m, cmd
			}
		}

		// Help overlay
		if m.showHelp {
			m.showHelp = false
			return m, nil
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return m, func() tea.Msg { return QuitMsg{} }

		case "j", "down":
			if m.cursor < len(m.filtered)-1 {
				m.cursor++
			}
		case "k", "up":
			if m.cursor > 0 {
				m.cursor--
			}

		case "tab":
			return m, func() tea.Msg { return switchToForwardsMsg{} }

		case "/":
			m.filtering = true
			m.filterInput.Focus()
			return m, textinput.Blink

		case "t":
			m.cycleTag()
			m.applyFilter()

		case "enter":
			if len(m.filtered) > 0 {
				host := m.filtered[m.cursor]
				m.store.UpdateLastConnected(host.ID)
				m.store.Save()
				return m, tea.ExecProcess(buildSSHCmd(host), func(err error) tea.Msg {
					return sshDoneMsg{err: err}
				})
			}

		case "a":
			return m, func() tea.Msg { return AddHostMsg{} }

		case "e":
			if len(m.filtered) > 0 {
				host := m.filtered[m.cursor]
				return m, func() tea.Msg { return EditHostMsg{Host: host} }
			}

		case "d":
			if len(m.filtered) > 0 {
				m.confirmDelete = true
				m.deleteTarget = m.filtered[m.cursor].ID
			}

		case "s":
			if len(m.filtered) > 0 {
				host := m.filtered[m.cursor]
				return m, func() tea.Msg { return openSCPMsg{host: host} }
			}

		case "p":
			if len(m.filtered) > 0 {
				host := m.filtered[m.cursor]
				return m, func() tea.Msg { return openForwardMsg{host: host} }
			}

		case "c":
			if len(m.filtered) > 0 {
				host := m.filtered[m.cursor]
				cmd := sshCmdString(host)
				copyToClipboard(cmd) // best-effort
				m.err = fmt.Errorf("%s", cmd)
			}

		case "?":
			m.showHelp = true
		}
	case sshDoneMsg:
		return m, m.Init()
	}

	return m, nil
}

type sshDoneMsg struct{ err error }

func (m *HostListModel) applyFilter() {
	query := strings.ToLower(m.filterInput.Value())
	m.filtered = nil

	for _, h := range m.hosts {
		// Tag filter (AND logic)
		if len(m.tagFilter) > 0 {
			match := true
			for _, t := range m.tagFilter {
				if !strings.Contains(strings.ToLower(h.Tags), strings.ToLower(t)) {
					match = false
					break
				}
			}
			if !match {
				continue
			}
		}

		// Text filter
		if query != "" {
			name := strings.ToLower(h.Name)
			host := strings.ToLower(h.Hostname)
			user := strings.ToLower(h.Username)
			tags := strings.ToLower(h.Tags)
			if !strings.Contains(name, query) && !strings.Contains(host, query) && !strings.Contains(user, query) && !strings.Contains(tags, query) {
				continue
			}
		}

		m.filtered = append(m.filtered, h)
	}

	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}
}

func (m *HostListModel) cycleTag() {
	if len(m.allTags) == 0 {
		return
	}

	if len(m.tagFilter) == 0 {
		m.tagFilter = []string{m.allTags[0]}
		return
	}

	// Find current single tag in allTags
	current := m.tagFilter[len(m.tagFilter)-1]
	idx := -1
	for i, t := range m.allTags {
		if t == current {
			idx = i
			break
		}
	}

	if idx >= 0 && idx < len(m.allTags)-1 {
		m.tagFilter = []string{m.allTags[idx+1]}
	} else {
		m.tagFilter = nil // Clear filter
	}
}

func (m HostListModel) View() string {
	if m.showHelp {
		return m.renderHelp()
	}

	var b strings.Builder

	// Title
	b.WriteString(renderTabs(true))
	if len(m.tagFilter) > 0 {
		b.WriteString("  ")
		for _, t := range m.tagFilter {
			b.WriteString(ActiveTagStyle.Render(" " + t + " "))
			b.WriteString(" ")
		}
	}
	b.WriteString("\n")

	// Filter
	if m.filtering {
		b.WriteString("  " + m.filterInput.View() + "\n")
	} else if m.filterInput.Value() != "" {
		b.WriteString(DimStyle.Render("  filter: "+m.filterInput.Value()) + "\n")
	}
	b.WriteString("\n")

	if len(m.filtered) == 0 {
		if len(m.hosts) == 0 {
			b.WriteString(DimStyle.Render("  No hosts. Press 'a' to add.") + "\n")
		} else {
			b.WriteString(DimStyle.Render("  No matching hosts.") + "\n")
		}
	} else {
		// Table header
		b.WriteString(m.renderHeader())
		b.WriteString("\n")

		// Calculate visible rows
		availableRows := m.height - 8
		if availableRows < 3 {
			availableRows = 3
		}

		// Viewport scrolling
		start := 0
		if m.cursor >= availableRows {
			start = m.cursor - availableRows + 1
		}
		end := start + availableRows
		if end > len(m.filtered) {
			end = len(m.filtered)
		}

		for i := start; i < end; i++ {
			h := m.filtered[i]
			line := m.renderRow(h)
			if i == m.cursor {
				b.WriteString(SelectedStyle.Render(line))
			} else {
				b.WriteString("  " + line)
			}
			b.WriteString("\n")
		}
	}

	// Status bar
	b.WriteString("\n")
	if m.confirmDelete {
		b.WriteString(ErrorStyle.Render("  Delete this host? (y/n)") + "\n")
	} else if m.err != nil {
		b.WriteString(ErrorStyle.Render("  "+m.err.Error()) + "\n")
	} else {
		status := fmt.Sprintf("  %d hosts", len(m.filtered))
		if len(m.filtered) != len(m.hosts) {
			status += fmt.Sprintf(" (of %d)", len(m.hosts))
		}
		b.WriteString(DimStyle.Render(status) + "\n")
	}

	// Help
	b.WriteString("\n")
	b.WriteString(HelpStyle.Render("  ") +
		HelpKeyStyle.Render("j/k") + HelpStyle.Render(" nav  ") +
		HelpKeyStyle.Render("/") + HelpStyle.Render(" filter  ") +
		HelpKeyStyle.Render("t") + HelpStyle.Render(" tag  ") +
		HelpKeyStyle.Render("enter") + HelpStyle.Render(" connect  ") +
		HelpKeyStyle.Render("a") + HelpStyle.Render("dd  ") +
		HelpKeyStyle.Render("e") + HelpStyle.Render("dit  ") +
		HelpKeyStyle.Render("d") + HelpStyle.Render("el  ") +
		HelpKeyStyle.Render("tab") + HelpStyle.Render(" forwards  ") +
		HelpKeyStyle.Render("?") + HelpStyle.Render(" help"))
	b.WriteString("\n")

	return b.String()
}

func (m HostListModel) renderHeader() string {
	if m.width < 40 {
		return "  " + HeaderStyle.Render(fmt.Sprintf("%-5s %-20s %-20s", "ID", "NAME", "HOST"))
	}
	if m.width < 70 {
		return "  " + HeaderStyle.Render(fmt.Sprintf("%-5s %-20s %-20s %5s %-8s", "ID", "NAME", "HOST", "PORT", "USER"))
	}
	return "  " + HeaderStyle.Render(fmt.Sprintf("%-5s %-25s %-20s %5s %-8s %s", "ID", "NAME", "HOST", "PORT", "USER", "TAGS"))
}

func (m HostListModel) renderRow(h db.Host) string {
	sn := h.ShortName
	if m.width < 40 {
		return fmt.Sprintf("%-5s %-20s %-20s", sn, truncate(h.Name, 20), truncate(h.Hostname, 20))
	}
	if m.width < 70 {
		return fmt.Sprintf("%-5s %-20s %-20s %5d %-8s", sn, truncate(h.Name, 20), truncate(h.Hostname, 20), h.Port, truncate(h.Username, 8))
	}
	return fmt.Sprintf("%-5s %-25s %-20s %5d %-8s %s", sn, truncate(h.Name, 25), truncate(h.Hostname, 20), h.Port, truncate(h.Username, 8), truncate(h.Tags, 20))
}

func (m HostListModel) renderHelp() string {
	help := TitleStyle.Render("Keybindings") + "\n\n"
	keys := []struct{ key, desc string }{
		{"j/k, up/down", "Navigate hosts"},
		{"/", "Filter (fuzzy search)"},
		{"t", "Cycle tag filter"},
		{"Enter", "SSH connect"},
		{"a", "Add new host"},
		{"e", "Edit selected host"},
		{"d", "Delete selected host"},
		{"Tab", "Switch to Forwards tab"},
		{"p", "Forwards for selected host"},
		{"s", "SCP file transfer"},
		{"c", "Copy SSH command"},
		{"?", "Toggle this help"},
		{"q, Ctrl+C", "Quit"},
	}
	for _, k := range keys {
		help += fmt.Sprintf("  %s%-14s%s %s\n",
			HelpKeyStyle.Render(""), HelpKeyStyle.Render(k.key), HelpStyle.Render(""), k.desc)
	}
	help += "\n" + HelpStyle.Render("  Press any key to close")
	return help
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 3 {
		return s[:n]
	}
	return s[:n-3] + "..."
}
