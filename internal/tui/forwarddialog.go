package tui

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/executor"
	"os/exec"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type ForwardModel struct {
	host     db.Host
	forwards []db.PortForward
	cursor   int
	active   map[int64]*exec.Cmd
	store    *db.Store
	addMode  bool
	inputs   [4]textinput.Model // label, localPort, remoteHost, remotePort
	focused  int
	width    int
	height   int
	err      error
}

type forwardBackMsg struct{}
type forwardsLoadedMsg struct{ forwards []db.PortForward }

func NewForwardModel(host db.Host, store *db.Store, width, height int) ForwardModel {
	var inputs [4]textinput.Model
	inputs[0] = textinput.New()
	inputs[0].Placeholder = "label (e.g. postgres)"
	inputs[1] = textinput.New()
	inputs[1].Placeholder = "local port"
	inputs[2] = textinput.New()
	inputs[2].Placeholder = "remote host (127.0.0.1)"
	inputs[2].SetValue("127.0.0.1")
	inputs[3] = textinput.New()
	inputs[3].Placeholder = "remote port"

	return ForwardModel{
		host:   host,
		store:  store,
		active: make(map[int64]*exec.Cmd),
		inputs: inputs,
		width:  width,
		height: height,
	}
}

func (m ForwardModel) Init() tea.Cmd {
	return func() tea.Msg {
		fwds, _ := m.store.ListForwards(m.host.ID)
		return forwardsLoadedMsg{forwards: fwds}
	}
}

func (m ForwardModel) Update(msg tea.Msg) (ForwardModel, tea.Cmd) {
	switch msg := msg.(type) {
	case forwardsLoadedMsg:
		m.forwards = msg.forwards
		return m, nil

	case tea.KeyMsg:
		if m.addMode {
			return m.updateAddMode(msg)
		}

		switch msg.String() {
		case "esc", "q":
			// Stop all active forwards
			for _, cmd := range m.active {
				if cmd.Process != nil {
					cmd.Process.Kill()
				}
			}
			return m, func() tea.Msg { return forwardBackMsg{} }

		case "j", "down":
			if m.cursor < len(m.forwards)-1 {
				m.cursor++
			}
		case "k", "up":
			if m.cursor > 0 {
				m.cursor--
			}

		case "enter":
			if len(m.forwards) > 0 {
				fwd := m.forwards[m.cursor]
				if cmd, ok := m.active[fwd.ID]; ok {
					// Stop
					if cmd.Process != nil {
						cmd.Process.Kill()
					}
					delete(m.active, fwd.ID)
				} else {
					// Start
					cmd := executor.ForwardCmd(m.host, fwd)
					if err := cmd.Start(); err != nil {
						m.err = err
					} else {
						m.active[fwd.ID] = cmd
					}
				}
			}

		case "a":
			m.addMode = true
			m.focused = 0
			for i := range m.inputs {
				m.inputs[i].SetValue("")
			}
			m.inputs[2].SetValue("127.0.0.1")
			m.inputs[0].Focus()
			return m, textinput.Blink

		case "d":
			if len(m.forwards) > 0 {
				fwd := m.forwards[m.cursor]
				if cmd, ok := m.active[fwd.ID]; ok {
					if cmd.Process != nil {
						cmd.Process.Kill()
					}
					delete(m.active, fwd.ID)
				}
				m.store.DeleteForward(fwd.ID)
				return m, m.Init()
			}
		}
	}
	return m, nil
}

func (m ForwardModel) updateAddMode(msg tea.KeyMsg) (ForwardModel, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.addMode = false
		m.inputs[m.focused].Blur()
		return m, nil
	case tea.KeyTab:
		m.inputs[m.focused].Blur()
		m.focused = (m.focused + 1) % 4
		m.inputs[m.focused].Focus()
		return m, textinput.Blink
	case tea.KeyEnter:
		label := m.inputs[0].Value()
		localPort, _ := strconv.Atoi(m.inputs[1].Value())
		remoteHost := m.inputs[2].Value()
		remotePort, _ := strconv.Atoi(m.inputs[3].Value())

		if label == "" || localPort == 0 || remotePort == 0 {
			m.err = fmt.Errorf("label, local port, and remote port are required")
			return m, nil
		}

		fwd := &db.PortForward{
			HostID:     m.host.ID,
			Label:      label,
			LocalPort:  localPort,
			RemoteHost: remoteHost,
			RemotePort: remotePort,
		}
		if err := m.store.CreateForward(fwd); err != nil {
			m.err = err
			return m, nil
		}
		m.store.Save()
		m.addMode = false
		m.inputs[m.focused].Blur()
		return m, m.Init()
	}

	var cmd tea.Cmd
	m.inputs[m.focused], cmd = m.inputs[m.focused].Update(msg)
	return m, cmd
}

func (m ForwardModel) View() string {
	var b strings.Builder

	b.WriteString(TitleStyle.Render(fmt.Sprintf("Port Forwards — %s", m.host.Name)) + "\n\n")

	if len(m.forwards) == 0 && !m.addMode {
		b.WriteString(DimStyle.Render("  No port forwards. Press 'a' to add.") + "\n")
	}

	for i, fwd := range m.forwards {
		status := " "
		if _, ok := m.active[fwd.ID]; ok {
			status = SuccessStyle.Render("*")
		}

		line := fmt.Sprintf("%s %-12s localhost:%d -> %s:%d", status, fwd.Label, fwd.LocalPort, fwd.RemoteHost, fwd.RemotePort)
		if i == m.cursor && !m.addMode {
			b.WriteString(SelectedStyle.Render(line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}

	if m.addMode {
		b.WriteString("\n" + SubtitleStyle.Render("  Add Forward") + "\n")
		labels := [4]string{"Label:", "Local Port:", "Remote Host:", "Remote Port:"}
		for i := 0; i < 4; i++ {
			b.WriteString(fmt.Sprintf("  %-14s %s\n", labels[i], m.inputs[i].View()))
		}
	}

	if m.err != nil {
		b.WriteString("\n" + ErrorStyle.Render("  "+m.err.Error()) + "\n")
	}

	b.WriteString("\n")
	if m.addMode {
		b.WriteString(HelpStyle.Render("  tab next  enter save  esc cancel"))
	} else {
		b.WriteString(HelpStyle.Render("  enter start/stop  a add  d delete  esc back"))
	}
	b.WriteString("\n")

	return b.String()
}
