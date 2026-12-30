package ui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type legacyOpenModel struct {
	dirty, target string
	confirmed     bool
	width         int
}

func (m legacyOpenModel) Init() tea.Cmd { return nil }

func (m legacyOpenModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEnter:
			m.confirmed = true
			return m, tea.Quit
		case tea.KeyEsc, tea.KeyCtrlC:
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m legacyOpenModel) View() string {
	body := fmt.Sprintf("Local changes or ignored files in:\n  %q", m.dirty)
	if m.dirty != m.target {
		body += fmt.Sprintf("\n\nSelected checkout:\n  %q", m.target)
	}
	body += "\n\nOpen the checkout without moving files?"
	return stTitle.Render("Migration paused") + "\n" + ansi.Wrap(body, max(1, m.width-1), "") + "\n\n" + stMeta.Render("enter open as-is    esc cancel")
}

func ConfirmLegacyOpen(dirty, target string) (bool, error) {
	final, err := tea.NewProgram(legacyOpenModel{dirty: dirty, target: target, width: 80}, tea.WithAltScreen()).Run()
	if err != nil {
		return false, err
	}
	return final.(legacyOpenModel).confirmed, nil
}
