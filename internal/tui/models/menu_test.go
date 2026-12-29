package models

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestNewMenuModel(t *testing.T) {
	m := NewMenuModel()

	if len(m.options) == 0 {
		t.Fatal("missing menu")
	}
	if m.selected != 0 {
		t.Errorf("Expected selected to be 0, got %d", m.selected)
	}

	if m.options[0].Action != "validate" {
		t.Errorf("Expected first option to be 'validate', got '%s'", m.options[0].Action)
	}

	if m.options[len(m.options)-1].Action != "quit" {
		t.Errorf("Expected last option to be 'quit', got '%s'", m.options[len(m.options)-1].Action)
	}
}

func TestMenuModel_Update_NavigateDown(t *testing.T) {
	m := NewMenuModel()

	// Navigate down
	updatedModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updatedModel.(MenuModel)

	if m.selected != 1 {
		t.Errorf("Expected selected to be 1, got %d", m.selected)
	}
}

func TestMenuModel_Update_NavigateUp(t *testing.T) {
	m := NewMenuModel()
	m.selected = 1

	// Navigate up
	updatedModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	m = updatedModel.(MenuModel)

	if m.selected != 0 {
		t.Errorf("Expected selected to be 0, got %d", m.selected)
	}
}

func TestMenuModel_Update_WrappingDown(t *testing.T) {
	m := NewMenuModel()
	m.selected = len(m.options) - 1 // Last option

	// Navigate down (should wrap to 0)
	updatedModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updatedModel.(MenuModel)

	if m.selected != 0 {
		t.Errorf("Expected selected to wrap to 0, got %d", m.selected)
	}
}

func TestMenuModel_Update_WrappingUp(t *testing.T) {
	m := NewMenuModel()
	m.selected = 0 // First option

	// Navigate up (should wrap to last)
	updatedModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updatedModel.(MenuModel)

	if m.selected != len(m.options)-1 {
		t.Errorf("Expected selected to wrap to %d, got %d", len(m.options)-1, m.selected)
	}
}

func TestMenuModel_Update_VimKeys(t *testing.T) {
	last := len(NewMenuModel().options) - 1
	tests := []struct {
		name     string
		key      string
		initial  int
		expected int
	}{
		{"j moves down", "j", 0, 1},
		{"k moves up", "k", 1, 0},
		{"j wraps at bottom", "j", last, 0},
		{"k wraps at top", "k", 0, last},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewMenuModel()
			m.selected = tt.initial

			updatedModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{rune(tt.key[0])}})
			m = updatedModel.(MenuModel)

			if m.selected != tt.expected {
				t.Errorf("Expected selected to be %d, got %d", tt.expected, m.selected)
			}
		})
	}
}

func TestMenuModel_Update_SelectOption(t *testing.T) {
	m := NewMenuModel()
	m.selected = 1 // Repair option

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	// Execute the command to get the message
	if cmd == nil {
		t.Fatal("Expected command to be non-nil")
	}

	msg := cmd()
	selectMsg, ok := msg.(MenuSelectMsg)
	if !ok {
		t.Fatal("Expected MenuSelectMsg")
	}

	if selectMsg.Action != "repair" {
		t.Errorf("Expected action 'repair', got '%s'", selectMsg.Action)
	}
}

func TestMenuModel_Update_QuitOption(t *testing.T) {
	m := NewMenuModel()
	m.selected = len(m.options) - 1 // Quit option

	updatedModel, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updatedModel.(MenuModel)

	if !m.quitting {
		t.Error("Expected quitting to be true")
	}

	// Should return tea.Quit command
	if cmd == nil {
		t.Fatal("Expected quit command to be non-nil")
	}
}

func TestMenuModel_Init(t *testing.T) {
	m := NewMenuModel()
	if cmd := m.Init(); cmd != nil {
		t.Error("Expected nil Init command")
	}
}

func TestMenuModel_Update_QuitKey(t *testing.T) {
	m := NewMenuModel()
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Error("Expected tea.Quit command")
	}
}

func TestMenuModel_Update_WindowSize(t *testing.T) {
	m := NewMenuModel()

	updatedModel, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updatedModel.(MenuModel)

	if m.width != 100 {
		t.Errorf("Expected width to be 100, got %d", m.width)
	}

	if m.height != 30 {
		t.Errorf("Expected height to be 30, got %d", m.height)
	}
}

func TestMenuModel_SelectedAction(t *testing.T) {
	m := NewMenuModel()

	expected := map[string]bool{"validate": true, "repair": true, "multi-validate": true, "multi-repair": true, "batch-validate": true, "batch-repair": true, "calibre-cleanup": true, "settings": true, "quit": true}
	for i := range m.options {
		m.selected = i
		action := m.SelectedAction()
		if !expected[action] {
			t.Fatalf("unexpected or duplicate action %q", action)
		}
		delete(expected, action)
	}
	if len(expected) != 0 {
		t.Errorf("missing actions %v", expected)
	}

}

func TestMenuModel_SelectedAction_OutOfBounds(t *testing.T) {
	m := NewMenuModel()
	m.selected = -1

	action := m.SelectedAction()
	if action != "" {
		t.Errorf("Expected empty action for out of bounds, got '%s'", action)
	}

	m.selected = 999
	action = m.SelectedAction()
	if action != "" {
		t.Errorf("Expected empty action for out of bounds, got '%s'", action)
	}
}

func TestMenuModel_View(t *testing.T) {
	m := NewMenuModel()

	view := m.View()

	if view == "" {
		t.Error("Expected non-empty view")
	}

	// View should contain option labels
	// Note: We're not checking exact rendering as it depends on lipgloss,
	// but we can check that the view is non-empty as a basic sanity check
}

func TestMenuModel_View_Quitting(t *testing.T) {
	m := NewMenuModel()
	m.quitting = true

	view := m.View()

	if view == "" {
		t.Error("Expected non-empty view when quitting")
	}
}

func TestMenuModel_Quitting(t *testing.T) {
	m := NewMenuModel()
	if m.Quitting() {
		t.Error("Expected Quitting false initially")
	}
	m.quitting = true
	if !m.Quitting() {
		t.Error("Expected Quitting true")
	}
}
