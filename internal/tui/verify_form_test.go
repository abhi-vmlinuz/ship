package tui

import (
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func TestVerifyKeyOpensTagPickerForm(t *testing.T) {
	m := sized(withProjects("ship"), 120, 36)
	m.Projects[0] = ProjectRow{
		Name: "ship", Path: "/p/ship", Latest: "v0.1.4",
		Tags:    []string{"v0.1.2", "v0.1.4", "v0.1.3-beta.1", "v0.1.3"},
		Targets: []string{"linux/amd64"},
	}
	m, effects := m.Update(key('v'))
	if len(effects) != 0 || m.Job != nil {
		t.Fatalf("verify key should open a form, effects=%+v job=%+v", effects, m.Job)
	}
	if m.Form == nil || m.Form.Action != "verify" {
		t.Fatalf("form = %+v", m.Form)
	}
	tagField := m.Form.Fields[fieldIndex(t, m.Form, "tag")]
	if tagField.Kind != "choice" || tagField.Value != "v0.1.4" {
		t.Fatalf("tag field = %+v", tagField)
	}
	wantTags := "v0.1.4,v0.1.3,v0.1.3-beta.1,v0.1.2"
	if got := strings.Join(tagField.Options, ","); got != wantTags {
		t.Fatalf("tag options = %q, want %q", got, wantTags)
	}
	out := plain(m.View())
	for _, want := range []string{"VERIFY SHIP", "Tag to verify", "[R] verify"} {
		if !strings.Contains(out, want) {
			t.Fatalf("verify form missing %q:\n%s", want, out)
		}
	}

	// Enter opens the tag picker; moving and confirming selects another tag.
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if m.Form.Picker == nil || m.Form.Picker.FieldKey != "tag" || m.Form.Picker.Multi {
		t.Fatalf("tag picker = %+v", m.Form.Picker)
	}
	m, _ = m.Update(KeyMsg{Type: KeyDown})
	m, _ = m.Update(KeyMsg{Type: KeyEnter})
	if got := m.Form.Fields[fieldIndex(t, m.Form, "tag")].Value; got != "v0.1.3" {
		t.Fatalf("picked tag = %q", got)
	}

	m, effects = m.Update(key('R'))
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	spec := effects[0].(StartJob).Spec
	if spec.Kind != "verify" || spec.Project != "ship" || spec.Path != "/p/ship" || spec.Tag != "v0.1.3" {
		t.Fatalf("spec = %+v", spec)
	}
}

func TestVerifyFormFallsBackToTextWithoutTags(t *testing.T) {
	m := sized(withProjects("x"), 120, 36)
	m.Projects[0] = ProjectRow{Name: "x", Path: "/p/x", Latest: "-"}
	m, _ = m.Update(key('v'))
	if m.Form == nil || m.Form.Action != "verify" {
		t.Fatalf("form = %+v", m.Form)
	}
	field := m.Form.Fields[0]
	if field.Kind != "text" || field.Placeholder == "" {
		t.Fatalf("tag field = %+v", field)
	}
	m, effects := m.Update(key('R'))
	if len(effects) != 1 {
		t.Fatalf("effects = %+v", effects)
	}
	spec := effects[0].(StartJob).Spec
	if spec.Kind != "verify" || spec.Tag != "" {
		t.Fatalf("spec = %+v", spec)
	}
}

func TestSettingsVerifyOpensTagForm(t *testing.T) {
	m := sized(withProjects("x"), 120, 36)
	m.Screen = ScreenSettings
	m.Settings = NewSettings(config.DefaultGlobal(), nil, "")
	m.Projects[0] = ProjectRow{Name: "x", Path: "/p/x", Latest: "v1.0.1", Tags: []string{"v1.0.0", "v1.0.1"}}
	m, effects := m.runSettingsAction("op.verify")
	if len(effects) != 0 || m.Form == nil || m.Form.Action != "verify" {
		t.Fatalf("form=%+v effects=%+v", m.Form, effects)
	}
	if got := m.Form.Fields[fieldIndex(t, m.Form, "tag")].Value; got != "v1.0.1" {
		t.Fatalf("selected tag = %q", got)
	}
}
