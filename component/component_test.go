package component_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/joestump/a2tea/component"
)

// JSON snippets in this file are sourced from the A2UI v0.9 specification
// and component reference:
//
//   - https://a2ui.org/specification/v0.9-a2ui/   (envelope + flow examples)
//   - https://a2ui.org/reference/components/      (per-component property tables)
//
// Where the reference page shows a property fragment rather than a full
// object, we expand it into the smallest complete object that exercises the
// required fields. Snippets that mirror full examples from the spec are
// flagged with a comment.

func TestUnmarshal_Catalog(t *testing.T) {
	cases := []struct {
		name string
		json string
		// check is given the decoded Component and should assert per-type
		// fields. The Kind() assertion is done by the framework.
		wantKind string
		check    func(t *testing.T, c component.Component)
	}{
		{
			// Card example (a2ui.org/reference/components/, Card row).
			name:     "Card",
			wantKind: component.KindCard,
			json: `{
				"id": "info-card",
				"component": "Card",
				"child": "card-content"
			}`,
			check: func(t *testing.T, c component.Component) {
				card, ok := c.(component.Card)
				if !ok {
					t.Fatalf("want Card, got %T", c)
				}
				if card.ID != "info-card" {
					t.Errorf("ID = %q, want %q", card.ID, "info-card")
				}
				if card.Child != "card-content" {
					t.Errorf("Child = %q, want %q", card.Child, "card-content")
				}
			},
		},
		{
			// Button example mirrors the spec's submit_button (v0.9 spec,
			// "Component Definition" section).
			name:     "Button",
			wantKind: component.KindButton,
			json: `{
				"id": "submit_button",
				"component": "Button",
				"child": "submit_button_label",
				"variant": "primary",
				"action": {
					"event": {
						"name": "submitContactForm",
						"context": {"formId": "contact_form_1"}
					}
				}
			}`,
			check: func(t *testing.T, c component.Component) {
				btn, ok := c.(component.Button)
				if !ok {
					t.Fatalf("want Button, got %T", c)
				}
				if btn.ID != "submit_button" {
					t.Errorf("ID = %q", btn.ID)
				}
				if btn.Variant != "primary" {
					t.Errorf("Variant = %q", btn.Variant)
				}
				if len(btn.Action) == 0 {
					t.Errorf("Action should be preserved as raw JSON")
				}
			},
		},
		{
			// Text example (spec: user_name Text with literal text value).
			name:     "Text/literal",
			wantKind: component.KindText,
			json: `{
				"id": "user_name",
				"component": "Text",
				"text": "John Doe"
			}`,
			check: func(t *testing.T, c component.Component) {
				txt, ok := c.(component.Text)
				if !ok {
					t.Fatalf("want Text, got %T", c)
				}
				if !txt.Text.IsLiteral() {
					t.Errorf("Text.Text should be a literal, got path=%q call=%q", txt.Text.Path, txt.Text.Call)
				}
				if s, _ := txt.Text.Literal.(string); s != "John Doe" {
					t.Errorf("Text literal = %v, want %q", txt.Text.Literal, "John Doe")
				}
			},
		},
		{
			// Text example with a data-binding path (v0.9 spec illustrates
			// path bindings throughout; this is the minimal form).
			name:     "Text/path-binding",
			wantKind: component.KindText,
			json: `{
				"id": "user_name",
				"component": "Text",
				"text": {"path": "/contact/firstName"},
				"variant": "h1"
			}`,
			check: func(t *testing.T, c component.Component) {
				txt := c.(component.Text)
				if !txt.Text.IsPath() {
					t.Errorf("expected path binding")
				}
				if txt.Text.Path != "/contact/firstName" {
					t.Errorf("path = %q", txt.Text.Path)
				}
				if txt.Variant != "h1" {
					t.Errorf("variant = %q", txt.Variant)
				}
			},
		},
		{
			// Row example (reference: toolbar Row with justify/align).
			name:     "Row",
			wantKind: component.KindRow,
			json: `{
				"id": "toolbar",
				"component": "Row",
				"children": ["btn1", "btn2"],
				"justify": "spaceBetween",
				"align": "center"
			}`,
			check: func(t *testing.T, c component.Component) {
				row := c.(component.Row)
				if row.Children.IsTemplate() {
					t.Errorf("Row.Children should be static IDs, not template")
				}
				if got := row.Children.IDs; len(got) != 2 || got[0] != "btn1" || got[1] != "btn2" {
					t.Errorf("Children.IDs = %v", got)
				}
				if row.Justify != "spaceBetween" || row.Align != "center" {
					t.Errorf("justify=%q align=%q", row.Justify, row.Align)
				}
			},
		},
		{
			// Column example (spec: form_container Column with three
			// children).
			name:     "Column",
			wantKind: component.KindColumn,
			json: `{
				"id": "form_container",
				"component": "Column",
				"children": ["header_row", "name_row", "submit_row"]
			}`,
			check: func(t *testing.T, c component.Component) {
				col := c.(component.Column)
				if len(col.Children.IDs) != 3 {
					t.Errorf("len(Children.IDs) = %d, want 3", len(col.Children.IDs))
				}
			},
		},
		{
			// TextField example (spec: first_name_field with path-bound
			// value).
			name:     "TextField",
			wantKind: component.KindTextField,
			json: `{
				"id": "first_name_field",
				"component": "TextField",
				"label": "First Name",
				"value": {"path": "/contact/firstName"},
				"textFieldType": "shortText"
			}`,
			check: func(t *testing.T, c component.Component) {
				tf := c.(component.TextField)
				if tf.Label != "First Name" {
					t.Errorf("label = %q", tf.Label)
				}
				if !tf.Value.IsPath() || tf.Value.Path != "/contact/firstName" {
					t.Errorf("value path = %q (isPath=%v)", tf.Value.Path, tf.Value.IsPath())
				}
				if tf.TextFieldType != "shortText" {
					t.Errorf("textFieldType = %q", tf.TextFieldType)
				}
			},
		},
		{
			// Modal example (reference: confirmation-modal with entry-point
			// and content child IDs).
			name:     "Modal",
			wantKind: component.KindModal,
			json: `{
				"id": "confirmation-modal",
				"component": "Modal",
				"entryPointChild": "open-modal-btn",
				"contentChild": "modal-body"
			}`,
			check: func(t *testing.T, c component.Component) {
				m := c.(component.Modal)
				if m.EntryPointChild != "open-modal-btn" || m.ContentChild != "modal-body" {
					t.Errorf("entry=%q content=%q", m.EntryPointChild, m.ContentChild)
				}
			},
		},
		{
			// Tabs example (reference: settings-tabs with two tabItems).
			name:     "Tabs",
			wantKind: component.KindTabs,
			json: `{
				"id": "settings-tabs",
				"component": "Tabs",
				"tabItems": [
					{"title": "General", "child": "general-tab"},
					{"title": "Advanced", "child": "advanced-tab"}
				]
			}`,
			check: func(t *testing.T, c component.Component) {
				tabs := c.(component.Tabs)
				if len(tabs.TabItems) != 2 {
					t.Fatalf("len(TabItems) = %d, want 2", len(tabs.TabItems))
				}
				if tabs.TabItems[0].Title != "General" || tabs.TabItems[0].Child != "general-tab" {
					t.Errorf("TabItems[0] = %+v", tabs.TabItems[0])
				}
				if tabs.TabItems[1].Title != "Advanced" || tabs.TabItems[1].Child != "advanced-tab" {
					t.Errorf("TabItems[1] = %+v", tabs.TabItems[1])
				}
			},
		},
		{
			// List/static example (reference: message-list with direction
			// vertical and static child IDs).
			name:     "List/static",
			wantKind: component.KindList,
			json: `{
				"id": "message-list",
				"component": "List",
				"children": ["msg-1", "msg-2", "msg-3"],
				"direction": "vertical"
			}`,
			check: func(t *testing.T, c component.Component) {
				l := c.(component.List)
				if l.Direction != "vertical" {
					t.Errorf("direction = %q", l.Direction)
				}
				if l.Children.IsTemplate() {
					t.Errorf("should be static")
				}
				if len(l.Children.IDs) != 3 {
					t.Errorf("len(Children.IDs) = %d", len(l.Children.IDs))
				}
			},
		},
		{
			// List/template example (spec: employee_list with template
			// children that expand against /employees).
			name:     "List/template",
			wantKind: component.KindList,
			json: `{
				"id": "employee_list",
				"component": "List",
				"children": {
					"path": "/employees",
					"componentId": "employee_card_template"
				}
			}`,
			check: func(t *testing.T, c component.Component) {
				l := c.(component.List)
				if !l.Children.IsTemplate() {
					t.Errorf("should be template")
				}
				if l.Children.TemplatePath != "/employees" {
					t.Errorf("template path = %q", l.Children.TemplatePath)
				}
				if l.Children.TemplateComponentID != "employee_card_template" {
					t.Errorf("template componentId = %q", l.Children.TemplateComponentID)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := component.Unmarshal(json.RawMessage(tc.json))
			if err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			if c.Kind() != tc.wantKind {
				t.Errorf("Kind() = %q, want %q", c.Kind(), tc.wantKind)
			}
			if tc.check != nil {
				tc.check(t, c)
			}
		})
	}
}

func TestUnmarshal_UnknownComponent(t *testing.T) {
	raw := json.RawMessage(`{"id": "x", "component": "Hologram"}`)
	_, err := component.Unmarshal(raw)
	if err == nil {
		t.Fatal("expected error for unknown component type, got nil")
	}
	if !errors.Is(err, component.ErrUnknownComponent) {
		t.Errorf("want errors.Is ErrUnknownComponent, got %v", err)
	}
	if !strings.Contains(err.Error(), "Hologram") {
		t.Errorf("error should mention the unknown type, got %q", err.Error())
	}
}

func TestUnmarshal_MissingDiscriminator(t *testing.T) {
	raw := json.RawMessage(`{"id": "x", "child": "y"}`)
	_, err := component.Unmarshal(raw)
	if err == nil {
		t.Fatal("expected error for missing discriminator")
	}
	if !errors.Is(err, component.ErrMissingDiscriminator) {
		t.Errorf("want errors.Is ErrMissingDiscriminator, got %v", err)
	}
}

func TestUnmarshal_MalformedJSON(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"empty", ``},
		{"trailing-garbage", `{"component": "Card", "id": "x"} oops`},
		{"unclosed-object", `{"component": "Card"`},
		{"discriminator-not-string", `{"component": 42}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := component.Unmarshal(json.RawMessage(tc.raw))
			if err == nil {
				t.Fatalf("expected error for malformed input %q", tc.raw)
			}
		})
	}
}

func TestUnmarshal_MalformedComponentPayload(t *testing.T) {
	// "component" matches a known type but the rest of the body is wrong:
	// children must be either an array of strings or a template object.
	raw := json.RawMessage(`{"id": "x", "component": "Row", "children": 42}`)
	_, err := component.Unmarshal(raw)
	if err == nil {
		t.Fatal("expected error for malformed Row.children")
	}
	if !strings.Contains(err.Error(), "Row") {
		t.Errorf("error should mention component type, got %q", err.Error())
	}
}

// TestNested verifies that the flat adjacency-list shape works end-to-end:
// a Card refers to a Column by ID, the Column refers to two Buttons by ID,
// and each Button refers to a Text label by ID. We decode all five entries
// out of the same components array and assert the IDs line up.
func TestNested_CardColumnButtons(t *testing.T) {
	// Modeled on the v0.9 spec's adjacency-list updateComponents payload.
	// Source: https://a2ui.org/specification/v0.9-a2ui/
	doc := `[
		{"id": "root", "component": "Card", "child": "form_container"},
		{"id": "form_container", "component": "Column", "children": ["ok_button", "cancel_button"]},
		{"id": "ok_button", "component": "Button", "child": "ok_label", "variant": "primary"},
		{"id": "cancel_button", "component": "Button", "child": "cancel_label"},
		{"id": "ok_label", "component": "Text", "text": "OK"},
		{"id": "cancel_label", "component": "Text", "text": "Cancel"}
	]`

	var entries []json.RawMessage
	if err := json.Unmarshal([]byte(doc), &entries); err != nil {
		t.Fatalf("decode adjacency list: %v", err)
	}

	byID := make(map[string]component.Component, len(entries))
	for _, raw := range entries {
		c, err := component.Unmarshal(raw)
		if err != nil {
			t.Fatalf("Unmarshal entry %s: %v", string(raw), err)
		}
		// Each concrete struct has an ID field; pull it out via a tiny
		// inner decode rather than a type switch.
		var head struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			t.Fatalf("decode id: %v", err)
		}
		byID[head.ID] = c
	}

	root, ok := byID["root"].(component.Card)
	if !ok {
		t.Fatalf("root is not a Card: %T", byID["root"])
	}
	if root.Child != "form_container" {
		t.Fatalf("root.Child = %q", root.Child)
	}

	col, ok := byID[root.Child].(component.Column)
	if !ok {
		t.Fatalf("form_container is not a Column: %T", byID[root.Child])
	}
	if got := col.Children.IDs; len(got) != 2 || got[0] != "ok_button" || got[1] != "cancel_button" {
		t.Fatalf("column.children = %v", got)
	}

	for _, btnID := range col.Children.IDs {
		btn, ok := byID[btnID].(component.Button)
		if !ok {
			t.Fatalf("%s is not a Button: %T", btnID, byID[btnID])
		}
		label, ok := byID[btn.Child].(component.Text)
		if !ok {
			t.Fatalf("%s.child %q is not a Text: %T", btnID, btn.Child, byID[btn.Child])
		}
		if !label.Text.IsLiteral() {
			t.Errorf("label %q should be a literal", btn.Child)
		}
	}

	if got, want := byID["ok_button"].(component.Button).Variant, "primary"; got != want {
		t.Errorf("ok_button variant = %q, want %q", got, want)
	}
}

// TestKindConstants is a smoke test that every Kind constant matches the
// PascalCase string the v0.9 spec defines. If anyone renames a constant or
// drifts away from the spec values, this catches it.
func TestKindConstants(t *testing.T) {
	cases := map[string]string{
		component.KindCard:      "Card",
		component.KindButton:    "Button",
		component.KindText:      "Text",
		component.KindRow:       "Row",
		component.KindColumn:    "Column",
		component.KindTextField: "TextField",
		component.KindModal:     "Modal",
		component.KindTabs:      "Tabs",
		component.KindList:      "List",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("Kind constant %q != spec value %q", got, want)
		}
	}
}
