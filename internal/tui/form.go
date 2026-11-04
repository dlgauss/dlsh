package tui

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/db"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	fieldName = iota
	fieldHostname
	fieldPort
	fieldUsername
	fieldIdentityKey
	fieldProxyJump
	fieldTags
	fieldNotes
	fieldCount
)

var fieldLabels = [fieldCount]string{
	"Name", "Hostname", "Port", "Username", "Identity Key", "Proxy Jump", "Tags", "Notes",
}

type FormModel struct {
	inputs  [fieldCount]textinput.Model
	focused int
	editing bool
	hostID  int64
	store   *db.Store
	err     error
	width   int
	height  int
}

func NewFormModel(store *db.Store, host *db.Host, width, height int) FormModel {
	var inputs [fieldCount]textinput.Model
	for i := range inputs {
		inputs[i] = textinput.New()
		inputs[i].CharLimit = 256
	}

	inputs[fieldName].Placeholder = "prod-api"
	inputs[fieldHostname].Placeholder = "10.0.1.50 or example.com"
	inputs[fieldPort].Placeholder = "22"
	inputs[fieldUsername].Placeholder = "admin"
	inputs[fieldIdentityKey].Placeholder = "default (ssh agent / ~/.ssh)"
	inputs[fieldProxyJump].Placeholder = "bastion (optional)"
	inputs[fieldTags].Placeholder = "prod,api (comma-separated)"
	inputs[fieldNotes].Placeholder = "optional notes"

	m := FormModel{
		inputs: inputs,
		store:  store,
		width:  width,
		height: height,
	}

	if host != nil {
		m.editing = true
		m.hostID = host.ID
		m.inputs[fieldName].SetValue(host.Name)
		m.inputs[fieldHostname].SetValue(host.Hostname)
		m.inputs[fieldPort].SetValue(strconv.Itoa(host.Port))
		m.inputs[fieldUsername].SetValue(host.Username)
		m.inputs[fieldIdentityKey].SetValue(host.IdentityKey)
		m.inputs[fieldProxyJump].SetValue(host.ProxyJump)
		m.inputs[fieldTags].SetValue(host.Tags)
		m.inputs[fieldNotes].SetValue(host.Notes)
	} else {
		m.inputs[fieldPort].SetValue("22")
		if u, err := user.Current(); err == nil {
			m.inputs[fieldUsername].SetValue(u.Username)
		}
	}

	m.inputs[0].Focus()
	return m
}

func (m FormModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m FormModel) Update(msg tea.Msg) (FormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEsc:
			return m, func() tea.Msg { return FormCancelledMsg{} }

		case tea.KeyCtrlS:
			return m, m.save()

		case tea.KeyEnter:
			if m.focused == fieldCount-1 {
				return m, m.save()
			}
			m.focusNext()
			return m, textinput.Blink

		case tea.KeyTab, tea.KeyDown:
			m.focusNext()
			return m, textinput.Blink

		case tea.KeyShiftTab, tea.KeyUp:
			m.focusPrev()
			return m, textinput.Blink
		}
	}

	var cmd tea.Cmd
	m.inputs[m.focused], cmd = m.inputs[m.focused].Update(msg)
	return m, cmd
}

func (m *FormModel) focusNext() {
	m.inputs[m.focused].Blur()
	m.focused = (m.focused + 1) % fieldCount
	m.inputs[m.focused].Focus()
}

func (m *FormModel) focusPrev() {
	m.inputs[m.focused].Blur()
	m.focused = (m.focused - 1 + fieldCount) % fieldCount
	m.inputs[m.focused].Focus()
}

func (m FormModel) validate() error {
	name := strings.TrimSpace(m.inputs[fieldName].Value())
	if name == "" {
		return fmt.Errorf("name is required")
	}
	if strings.ContainsAny(name, " \t") {
		return fmt.Errorf("name cannot contain spaces")
	}

	if strings.TrimSpace(m.inputs[fieldHostname].Value()) == "" {
		return fmt.Errorf("hostname is required")
	}

	portStr := strings.TrimSpace(m.inputs[fieldPort].Value())
	if portStr == "" {
		portStr = "22"
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("port must be 1-65535")
	}

	if strings.TrimSpace(m.inputs[fieldUsername].Value()) == "" {
		return fmt.Errorf("username is required")
	}

	return validateIdentityKey(strings.TrimSpace(m.inputs[fieldIdentityKey].Value()))
}

// validateIdentityKey catches mistyped key paths. Empty means ssh's defaults.
func validateIdentityKey(path string) error {
	if path == "" {
		return nil
	}
	resolved := path
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		resolved = filepath.Join(home, rest)
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return fmt.Errorf("identity key not found: %s (leave empty for the default)", path)
	}
	return nil
}

func (m FormModel) save() tea.Cmd {
	return func() tea.Msg {
		if err := m.validate(); err != nil {
			return formErrorMsg{err: err}
		}

		port, _ := strconv.Atoi(strings.TrimSpace(m.inputs[fieldPort].Value()))
		if port == 0 {
			port = 22
		}

		h := db.Host{
			Name:        strings.TrimSpace(m.inputs[fieldName].Value()),
			Hostname:    strings.TrimSpace(m.inputs[fieldHostname].Value()),
			Port:        port,
			Username:    strings.TrimSpace(m.inputs[fieldUsername].Value()),
			IdentityKey: strings.TrimSpace(m.inputs[fieldIdentityKey].Value()),
			ProxyJump:   strings.TrimSpace(m.inputs[fieldProxyJump].Value()),
			Tags:        strings.TrimSpace(m.inputs[fieldTags].Value()),
			Notes:       strings.TrimSpace(m.inputs[fieldNotes].Value()),
		}

		if m.editing {
			h.ID = m.hostID
			if err := m.store.UpdateHost(&h); err != nil {
				return formErrorMsg{err: err}
			}
		} else {
			if err := m.store.CreateHost(&h); err != nil {
				return formErrorMsg{err: err}
			}
		}

		m.store.Save()
		syncSSHConfig(m.store)
		return HostSavedMsg{Host: h}
	}
}

type formErrorMsg struct{ err error }

func (m FormModel) View() string {
	var b strings.Builder

	title := "Add Host"
	if m.editing {
		title = "Edit Host"
	}
	b.WriteString(TitleStyle.Render(title) + "\n\n")

	for i := 0; i < fieldCount; i++ {
		label := fmt.Sprintf("  %-14s", fieldLabels[i]+":")
		if i == m.focused {
			b.WriteString(label + m.inputs[i].View() + "\n")
		} else {
			b.WriteString(DimStyle.Render(label) + m.inputs[i].View() + "\n")
		}
	}

	if m.err != nil {
		b.WriteString("\n" + ErrorStyle.Render("  "+m.err.Error()) + "\n")
	}

	b.WriteString("\n" + HelpStyle.Render("  tab next  shift+tab prev  enter/ctrl+s save  esc cancel") + "\n")
	return b.String()
}
