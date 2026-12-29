package models

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestNewSettingsModel(t *testing.T) {
	m := NewSettingsModel(4, false, 80, 24)
	if m.jobs != 4 {
		t.Errorf("expected jobs 4, got %d", m.jobs)
	}

}

func TestSettingsModel_Update_ChangeJobs(t *testing.T) {
	m := NewSettingsModel(4, false, 80, 24)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'+'}})
	m = updated.(SettingsModel)
	if m.jobs != 5 {
		t.Errorf("expected jobs 5, got %d", m.jobs)
	}
}

func TestSettingsModel_Update_ToggleAggressive(t *testing.T) {
	m := NewSettingsModel(4, false, 80, 24)
	m.selected = 1
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = updated.(SettingsModel)
	if !m.aggressive {
		t.Error("expected aggressive true")
	}
}

func TestSettingsModel_Update_Save(t *testing.T) {
	m := NewSettingsModel(4, false, 80, 24)
	m.selected = 4
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected save command")
	}
	msg := cmd()
	saveMsg, ok := msg.(SettingsSaveMsg)
	if !ok {
		t.Fatalf("expected SettingsSaveMsg, got %T", msg)
	}
	if saveMsg.Jobs != 4 {
		t.Errorf("expected jobs 4, got %d", saveMsg.Jobs)
	}
	if saveMsg.Aggressive {
		t.Error("expected aggressive false")
	}
}
