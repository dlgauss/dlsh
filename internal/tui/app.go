// Package tui implements the bubbletea terminal UI for dlsh, including
// the password prompt, host list, add/edit form, SCP dialog, and port
// forward manager.
package tui

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"github.com/dlgauss/dlsh/internal/tunnel"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
)

type AppState int

const (
	StatePassword AppState = iota
	StateHostList
	StateForm
	StateSCP
	StateForward
)

type AppModel struct {
	state    AppState
	password PasswordModel
	hostList HostListModel
	form     FormModel
	scp      SCPModel
	forward  ForwardModel
	store    *db.Store
	tunnels  *tunnel.Manager
	width    int
	height   int
	dbPath   string
	saltPath string
	err      error
	quitting bool
}

func NewApp(dbPath, saltPath string, firstRun bool) AppModel {
	return AppModel{
		state:    StatePassword,
		password: NewPasswordModel(firstRun, dbPath, saltPath),
		tunnels:  tunnel.NewManager(filepath.Join(filepath.Dir(dbPath), "fwd")),
		dbPath:   dbPath,
		saltPath: saltPath,
	}
}

func (m AppModel) Init() tea.Cmd {
	return m.password.Init()
}

func (m AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.hostList.width = msg.Width
		m.hostList.height = msg.Height
		m.forward.width = msg.Width
		m.forward.height = msg.Height
		return m, nil

	case PasswordEnteredMsg:
		store, err := db.Open(m.dbPath, msg.Key)
		if err != nil {
			m.err = fmt.Errorf("failed to open database: %w", err)
			m.password.unlocking = false
			m.password.err = m.err
			return m, nil
		}
		m.store = store
		m.state = StateHostList
		m.hostList = NewHostListModel(store, m.tunnels, m.width, m.height)
		m.forward = NewForwardModel(store, m.tunnels, m.width, m.height)
		return m, m.hostList.Init()

	case PasswordErrorMsg:
		m.password.unlocking = false
		m.password.err = msg.Err
		m.password.input.SetValue("")
		m.password.confirm.SetValue("")
		m.password.confirming = false
		m.password.input.Focus()
		return m, nil

	case HostSavedMsg:
		m.state = StateHostList
		m.hostList = NewHostListModel(m.store, m.tunnels, m.width, m.height)
		return m, tea.Batch(m.hostList.Init(), m.applyHostTunnelChanges(msg.Host))

	case FormCancelledMsg:
		m.state = StateHostList
		return m, nil

	case EditHostMsg:
		m.state = StateForm
		m.form = NewFormModel(m.store, &msg.Host, m.width, m.height)
		return m, m.form.Init()

	case AddHostMsg:
		m.state = StateForm
		m.form = NewFormModel(m.store, nil, m.width, m.height)
		return m, m.form.Init()

	case formErrorMsg:
		m.form.err = msg.err
		return m, nil

	case openSCPMsg:
		m.state = StateSCP
		m.scp = NewSCPModel(msg.host, m.width, m.height)
		return m, m.scp.Init()

	case scpCancelledMsg:
		m.state = StateHostList
		return m, nil

	case openForwardMsg:
		m.state = StateForward
		return m, m.forward.activate(msg.host.ID)

	case switchToForwardsMsg:
		m.state = StateForward
		return m, m.forward.activate(0)

	case forwardBackMsg:
		m.state = StateHostList
		return m, nil

	case QuitMsg:
		m.quitting = true
		if m.store != nil {
			m.store.Close()
		}
		return m, tea.Quit
	}

	var cmd tea.Cmd
	switch m.state {
	case StatePassword:
		m.password, cmd = m.password.Update(msg)
	case StateHostList:
		m.hostList, cmd = m.hostList.Update(msg)
	case StateForm:
		m.form, cmd = m.form.Update(msg)
	case StateSCP:
		m.scp, cmd = m.scp.Update(msg)
	case StateForward:
		m.forward, cmd = m.forward.Update(msg)
	}
	return m, cmd
}

func (m AppModel) View() string {
	if m.quitting {
		return ""
	}

	if m.width > 0 && m.width < 30 {
		return ErrorStyle.Render("Terminal too narrow (min 30 columns)")
	}

	switch m.state {
	case StatePassword:
		return m.password.View()
	case StateHostList:
		return m.hostList.View()
	case StateForm:
		return m.form.View()
	case StateSCP:
		return m.scp.View()
	case StateForward:
		return m.forward.View()
	default:
		return ""
	}
}

// applyHostTunnelChanges carries a host edit over to its running tunnels.
func (m AppModel) applyHostTunnelChanges(host db.Host) tea.Cmd {
	store := m.store
	tunnels := m.tunnels
	return func() tea.Msg {
		fwds, err := store.ListForwards(host.ID)
		if err != nil {
			return nil
		}
		for _, fwd := range fwds {
			applyTunnelChange(tunnels, host, fwd)
		}
		return nil
	}
}

// renderTabs draws the top-level tab bar.
func renderTabs(hostsActive bool) string {
	hosts, forwards := DimStyle.Render(" Hosts "), SelectedStyle.Render(" Forwards ")
	if hostsActive {
		hosts, forwards = SelectedStyle.Render(" Hosts "), DimStyle.Render(" Forwards ")
	}
	return TitleStyle.Render("dlsh") + "  " + hosts + " " + forwards
}

// Messages for state transitions
type QuitMsg struct{}
type AddHostMsg struct{}
type EditHostMsg struct{ Host db.Host }
type HostSavedMsg struct{ Host db.Host }
type FormCancelledMsg struct{}
type openSCPMsg struct{ host db.Host }
type openForwardMsg struct{ host db.Host }
