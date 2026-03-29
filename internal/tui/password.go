package tui

import (
	"fmt"
	"github.com/dlgauss/dlsh/internal/crypto"
	"os"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type PasswordEnteredMsg struct {
	Key  []byte
	Salt []byte
}

type PasswordErrorMsg struct {
	Err error
}

type PasswordModel struct {
	input      textinput.Model
	confirm    textinput.Model
	firstRun   bool
	confirming bool
	err        error
	unlocking  bool
	dbPath     string
	saltPath   string
}

func NewPasswordModel(firstRun bool, dbPath, saltPath string) PasswordModel {
	ti := textinput.New()
	ti.Placeholder = "master password"
	ti.EchoMode = textinput.EchoPassword
	ti.EchoCharacter = '*'
	ti.Focus()

	ci := textinput.New()
	ci.Placeholder = "confirm password"
	ci.EchoMode = textinput.EchoPassword
	ci.EchoCharacter = '*'

	return PasswordModel{
		input:    ti,
		confirm:  ci,
		firstRun: firstRun,
		dbPath:   dbPath,
		saltPath: saltPath,
	}
}

func (m PasswordModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m PasswordModel) Update(msg tea.Msg) (PasswordModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEsc, tea.KeyCtrlC:
			return m, tea.Quit

		case tea.KeyEnter:
			if m.unlocking {
				return m, nil
			}

			if m.firstRun && !m.confirming {
				if m.input.Value() == "" {
					m.err = fmt.Errorf("password cannot be empty")
					return m, nil
				}
				m.confirming = true
				m.err = nil
				m.input.Blur()
				m.confirm.Focus()
				return m, textinput.Blink
			}

			if m.firstRun && m.confirming {
				if m.input.Value() != m.confirm.Value() {
					m.err = fmt.Errorf("passwords do not match")
					m.confirming = false
					m.input.SetValue("")
					m.confirm.SetValue("")
					m.input.Focus()
					m.confirm.Blur()
					return m, textinput.Blink
				}
				m.unlocking = true
				m.err = nil
				return m, m.setupNewDB()
			}

			// Existing DB: unlock
			if m.input.Value() == "" {
				m.err = fmt.Errorf("password cannot be empty")
				return m, nil
			}
			m.unlocking = true
			m.err = nil
			return m, m.unlockDB()
		}
	}

	var cmd tea.Cmd
	if m.confirming {
		m.confirm, cmd = m.confirm.Update(msg)
	} else {
		m.input, cmd = m.input.Update(msg)
	}
	return m, cmd
}

func (m PasswordModel) View() string {
	var s string

	s += TitleStyle.Render("dlsh") + " — "
	if m.firstRun {
		s += SubtitleStyle.Render("first run setup") + "\n\n"
	} else {
		s += SubtitleStyle.Render("enter password to unlock") + "\n\n"
	}

	if m.unlocking {
		s += DimStyle.Render("  Unlocking...") + "\n"
		return s
	}

	s += "  Password: " + m.input.View() + "\n"

	if m.firstRun {
		if m.confirming {
			s += "  Confirm:  " + m.confirm.View() + "\n"
		}
	}

	if m.err != nil {
		s += "\n" + ErrorStyle.Render("  "+m.err.Error()) + "\n"
	}

	s += "\n" + HelpStyle.Render("  enter confirm  esc quit") + "\n"
	return s
}

func (m PasswordModel) setupNewDB() tea.Cmd {
	return func() tea.Msg {
		salt, err := crypto.GenerateSalt()
		if err != nil {
			return PasswordErrorMsg{Err: err}
		}
		key := crypto.DeriveKey(m.input.Value(), salt)
		if err := crypto.SaveSalt(m.saltPath, salt); err != nil {
			return PasswordErrorMsg{Err: err}
		}
		return PasswordEnteredMsg{Key: key, Salt: salt}
	}
}

func (m PasswordModel) unlockDB() tea.Cmd {
	return func() tea.Msg {
		salt, err := crypto.LoadSalt(m.saltPath)
		if err != nil {
			return PasswordErrorMsg{Err: fmt.Errorf("cannot read salt file: %w", err)}
		}
		key := crypto.DeriveKey(m.input.Value(), salt)

		// Verify we can decrypt the DB
		encrypted, err := os.ReadFile(m.dbPath)
		if err != nil {
			return PasswordErrorMsg{Err: fmt.Errorf("cannot read database: %w", err)}
		}
		_, err = crypto.Decrypt(encrypted, key)
		if err != nil {
			return PasswordErrorMsg{Err: fmt.Errorf("wrong password")}
		}

		return PasswordEnteredMsg{Key: key, Salt: salt}
	}
}
