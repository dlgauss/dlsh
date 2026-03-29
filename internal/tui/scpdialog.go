package tui

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/executor"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type SCPModel struct {
	host       db.Host
	download   bool
	remotePath textinput.Model
	localPath  textinput.Model
	focused    int // 0=direction, 1=remote, 2=local
	running    bool
	result     string
	err        error
	width      int
	height     int
}

type scpCompleteMsg struct{ err error }
type scpCancelledMsg struct{}

func NewSCPModel(host db.Host, width, height int) SCPModel {
	rp := textinput.New()
	rp.Placeholder = "/var/log/app.log"
	rp.CharLimit = 512

	lp := textinput.New()
	lp.Placeholder = "./app.log"
	lp.CharLimit = 512

	return SCPModel{
		host:       host,
		download:   true,
		remotePath: rp,
		localPath:  lp,
		focused:    1,
		width:      width,
		height:     height,
	}
}

func (m SCPModel) Init() tea.Cmd {
	m.remotePath.Focus()
	return textinput.Blink
}

func (m SCPModel) Update(msg tea.Msg) (SCPModel, tea.Cmd) {
	switch msg := msg.(type) {
	case scpCompleteMsg:
		m.running = false
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.result = "Transfer complete!"
		}
		return m, nil

	case tea.KeyMsg:
		if m.running {
			return m, nil
		}

		switch msg.Type {
		case tea.KeyEsc:
			return m, func() tea.Msg { return scpCancelledMsg{} }

		case tea.KeyTab:
			m.focused = (m.focused + 1) % 3
			m.remotePath.Blur()
			m.localPath.Blur()
			switch m.focused {
			case 1:
				m.remotePath.Focus()
			case 2:
				m.localPath.Focus()
			}
			return m, textinput.Blink

		case tea.KeyEnter:
			if m.focused == 0 {
				m.download = !m.download
				return m, nil
			}
			// Start transfer
			remote := m.remotePath.Value()
			local := m.localPath.Value()
			if remote == "" || local == "" {
				m.err = fmt.Errorf("both paths are required")
				return m, nil
			}
			m.running = true
			m.err = nil
			m.result = ""
			return m, func() tea.Msg {
				err := executor.RunSCP(m.host, remote, local, m.download)
				return scpCompleteMsg{err: err}
			}
		}

		// Toggle direction on 'd' when focused on direction
		if m.focused == 0 && msg.String() == "d" {
			m.download = !m.download
			return m, nil
		}
	}

	var cmd tea.Cmd
	switch m.focused {
	case 1:
		m.remotePath, cmd = m.remotePath.Update(msg)
	case 2:
		m.localPath, cmd = m.localPath.Update(msg)
	}
	return m, cmd
}

func (m SCPModel) View() string {
	var b strings.Builder

	b.WriteString(TitleStyle.Render(fmt.Sprintf("SCP — %s", m.host.Name)) + "\n\n")

	dir := "Download"
	if !m.download {
		dir = "Upload"
	}
	dirLine := fmt.Sprintf("  Direction:   [%s]", dir)
	if m.focused == 0 {
		b.WriteString(SelectedStyle.Render(dirLine) + "\n")
	} else {
		b.WriteString(dirLine + "\n")
	}

	b.WriteString("  Remote path: " + m.remotePath.View() + "\n")
	b.WriteString("  Local path:  " + m.localPath.View() + "\n")

	if m.running {
		b.WriteString("\n" + DimStyle.Render("  Transferring...") + "\n")
	}
	if m.result != "" {
		b.WriteString("\n" + SuccessStyle.Render("  "+m.result) + "\n")
	}
	if m.err != nil {
		b.WriteString("\n" + ErrorStyle.Render("  "+m.err.Error()) + "\n")
	}

	b.WriteString("\n" + HelpStyle.Render("  tab switch  enter start/toggle  esc back") + "\n")
	return b.String()
}
