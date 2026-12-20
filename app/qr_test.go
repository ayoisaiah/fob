//nolint:testpackage // Tests unexported qrViewerModel state directly.
package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/ayoisaiah/fob/internal/config"
)

func TestQRViewerModel(t *testing.T) {
	state := newQRState("github:work", []string{"█▀▄█", "▄█▀▄"})
	m := newQRViewerModel(state, config.ThemeDark, nil)

	if cmd := m.Init(); cmd != nil {
		t.Fatal("expected nil Init cmd for explicit dark theme")
	}

	v := m.View()
	if !v.AltScreen {
		t.Fatal("expected QR viewer to use alt screen")
	}

	if !strings.Contains(v.Content, "github:work") ||
		!strings.Contains(v.Content, "press any key to close") {
		t.Fatalf("unexpected QR viewer view:\n%s", v.Content)
	}

	_, cmd := m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if cmd == nil {
		t.Fatal("expected any key press to quit QR viewer")
	}

	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", cmd())
	}
}
