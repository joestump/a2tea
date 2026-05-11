// Package component defines the typed union of A2UI components that a2tea
// understands. Each concrete type corresponds to one component type in the
// A2UI v0.9 basic catalog.
//
// Schema reference:
//   - https://a2ui.org/specification/v0.9-a2ui/
//   - https://a2ui.org/reference/components/
//
// Wire shape (v0.9, flat-string discriminator):
//
//	{
//	  "id": "submit_button",
//	  "component": "Button",
//	  "child": "submit_button_label",
//	  "variant": "primary"
//	}
//
// A2UI delivers components as a flat adjacency list keyed by ID; container
// components reference their children by ID via "child" (single) or
// "children" (array). a2tea's component package decodes individual component
// objects — assembling the adjacency list into a renderable tree is the
// renderer's job.
package component

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Component is the closed union of A2UI components a2tea understands.
//
// Implementations correspond one-to-one with entries in the A2UI v0.9 basic
// catalog. New component types MUST be added here AND to the dispatch switch
// in Unmarshal, otherwise they will be rejected with ErrUnknownComponent.
type Component interface {
	// Kind returns the PascalCase A2UI component type name
	// ("Card", "Button", "Text", ...). It matches the JSON "component"
	// discriminator and is the dispatch key used by renderers and event
	// routers.
	Kind() string
}

// Component type constants. Single source of truth so renderers, event
// routers, and tests can reference component types without stringly-typed
// drift.
const (
	KindCard      = "Card"
	KindButton    = "Button"
	KindText      = "Text"
	KindRow       = "Row"
	KindColumn    = "Column"
	KindTextField = "TextField"
	KindModal     = "Modal"
	KindTabs      = "Tabs"
	KindList      = "List"
)

// Accessibility carries A2UI accessibility attributes. The v0.9 spec defines
// this as an open object; we preserve it as raw JSON so we don't lose fields
// the renderer doesn't yet understand.
type Accessibility = json.RawMessage

// Value is the A2UI "value" / data-binding type. A value may be a JSON
// literal (string, number, bool), a path binding ({"path": "..."}), or a
// function call ({"call": "...", "args": {...}}). We capture both the raw
// JSON (so renderers can re-serialize losslessly) and the decoded common
// forms.
//
// Per the v0.9 spec, "value" on TextField etc. may be a literal or a binding;
// renderers should check IsPath / IsLiteral before reaching into Raw.
type Value struct {
	// Raw is the original JSON, preserved verbatim. Always populated when
	// the Value was decoded from JSON; renderers that need full fidelity
	// (e.g. for echoing back in updateDataModel) should use this.
	Raw json.RawMessage

	// Literal is the decoded JSON literal when the value is not an object
	// (string, number, bool, null). For object values (path/call bindings)
	// this is nil.
	Literal any

	// Path is the binding path when the value is {"path": "..."}. Empty
	// otherwise.
	Path string

	// Call is the function name when the value is {"call": "...", "args":
	// ...}. Empty otherwise.
	Call string

	// CallArgs is the raw args object when Call is non-empty.
	CallArgs json.RawMessage
}

// IsPath reports whether this value is a path binding.
func (v Value) IsPath() bool { return v.Path != "" }

// IsCall reports whether this value is a function-call binding.
func (v Value) IsCall() bool { return v.Call != "" }

// IsLiteral reports whether this value is a JSON literal (string, number,
// bool, null) rather than a binding object.
func (v Value) IsLiteral() bool { return !v.IsPath() && !v.IsCall() }

// UnmarshalJSON decodes a Value, distinguishing literal forms from binding
// objects.
func (v *Value) UnmarshalJSON(raw []byte) error {
	v.Raw = append(v.Raw[:0], raw...)

	// Try as an object first.
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err == nil && obj != nil {
		if p, ok := obj["path"]; ok {
			if err := json.Unmarshal(p, &v.Path); err != nil {
				return fmt.Errorf("a2tea/component: decode value.path: %w", err)
			}
			return nil
		}
		if c, ok := obj["call"]; ok {
			if err := json.Unmarshal(c, &v.Call); err != nil {
				return fmt.Errorf("a2tea/component: decode value.call: %w", err)
			}
			if a, ok := obj["args"]; ok {
				v.CallArgs = append(v.CallArgs[:0], a...)
			}
			return nil
		}
		// Object with neither path nor call — store as literal-any.
		var lit any
		if err := json.Unmarshal(raw, &lit); err != nil {
			return fmt.Errorf("a2tea/component: decode value object: %w", err)
		}
		v.Literal = lit
		return nil
	}

	// Fall back to literal.
	var lit any
	if err := json.Unmarshal(raw, &lit); err != nil {
		return fmt.Errorf("a2tea/component: decode value literal: %w", err)
	}
	v.Literal = lit
	return nil
}

// MarshalJSON re-emits the value, preferring Raw when present so round-trips
// are lossless.
func (v Value) MarshalJSON() ([]byte, error) {
	if len(v.Raw) > 0 {
		return v.Raw, nil
	}
	if v.IsPath() {
		return json.Marshal(struct {
			Path string `json:"path"`
		}{v.Path})
	}
	if v.IsCall() {
		return json.Marshal(struct {
			Call string          `json:"call"`
			Args json.RawMessage `json:"args,omitempty"`
		}{v.Call, v.CallArgs})
	}
	return json.Marshal(v.Literal)
}

// ChildrenSpec models the "children" property of List/Row/Column. In static
// form it is an array of component IDs; in template form it is an object
// {"path": "...", "componentId": "..."} that expands at render time against
// the data model.
type ChildrenSpec struct {
	// Raw is the original JSON, preserved verbatim.
	Raw json.RawMessage

	// IDs is populated when children is a static array of component IDs.
	IDs []string

	// TemplatePath is populated when children is a template object.
	TemplatePath string

	// TemplateComponentID is populated when children is a template object.
	TemplateComponentID string
}

// IsTemplate reports whether this children spec is a template expansion
// rather than a static list of IDs.
func (c ChildrenSpec) IsTemplate() bool { return c.TemplatePath != "" || c.TemplateComponentID != "" }

// UnmarshalJSON decodes a ChildrenSpec, accepting either an array of strings
// or a {"path": ..., "componentId": ...} object.
func (c *ChildrenSpec) UnmarshalJSON(raw []byte) error {
	c.Raw = append(c.Raw[:0], raw...)

	// Try array form first.
	var ids []string
	if err := json.Unmarshal(raw, &ids); err == nil {
		c.IDs = ids
		return nil
	}

	// Try template-object form.
	var tmpl struct {
		Path        string `json:"path"`
		ComponentID string `json:"componentId"`
	}
	if err := json.Unmarshal(raw, &tmpl); err != nil {
		return fmt.Errorf("a2tea/component: decode children: %w", err)
	}
	if tmpl.Path == "" && tmpl.ComponentID == "" {
		return errors.New("a2tea/component: children must be an array of IDs or a {path, componentId} template object")
	}
	c.TemplatePath = tmpl.Path
	c.TemplateComponentID = tmpl.ComponentID
	return nil
}

// MarshalJSON re-emits the children spec, preferring Raw for lossless
// round-trips.
func (c ChildrenSpec) MarshalJSON() ([]byte, error) {
	if len(c.Raw) > 0 {
		return c.Raw, nil
	}
	if c.IsTemplate() {
		return json.Marshal(struct {
			Path        string `json:"path"`
			ComponentID string `json:"componentId"`
		}{c.TemplatePath, c.TemplateComponentID})
	}
	if c.IDs == nil {
		return []byte("[]"), nil
	}
	return json.Marshal(c.IDs)
}

// Action models the action attached to a Button. The v0.9 spec defines this
// as an open object (typically {"event": {"name": "...", "context": {...}}});
// we capture it as raw JSON because renderers/event routers handle the
// interpretation and we don't want to constrain the shape prematurely.
type Action = json.RawMessage

// Card is a container with elevation/border and padding that wraps a single
// child component referenced by ID.
type Card struct {
	ID            string        `json:"id"`
	Child         string        `json:"child"`
	Accessibility Accessibility `json:"accessibility,omitempty"`
	Weight        *float64      `json:"weight,omitempty"`
}

// Kind implements Component.
func (Card) Kind() string { return KindCard }

// MarshalJSON adds the "component" discriminator.
func (c Card) MarshalJSON() ([]byte, error) {
	type alias Card
	return json.Marshal(struct {
		Component string `json:"component"`
		alias
	}{KindCard, alias(c)})
}

// Button is a clickable button that triggers an Action. Its visible content
// is whichever component is referenced by Child.
type Button struct {
	ID            string        `json:"id"`
	Child         string        `json:"child"`
	Variant       string        `json:"variant,omitempty"`
	Action        Action        `json:"action,omitempty"`
	Accessibility Accessibility `json:"accessibility,omitempty"`
	Weight        *float64      `json:"weight,omitempty"`
}

// Kind implements Component.
func (Button) Kind() string { return KindButton }

// MarshalJSON adds the "component" discriminator.
func (b Button) MarshalJSON() ([]byte, error) {
	type alias Button
	return json.Marshal(struct {
		Component string `json:"component"`
		alias
	}{KindButton, alias(b)})
}

// Text displays text content with an optional style variant. The text field
// is a Value because it may be a literal string or a data binding.
type Text struct {
	ID            string        `json:"id"`
	Text          Value         `json:"text"`
	Variant       string        `json:"variant,omitempty"`
	Accessibility Accessibility `json:"accessibility,omitempty"`
	Weight        *float64      `json:"weight,omitempty"`
}

// Kind implements Component.
func (Text) Kind() string { return KindText }

// MarshalJSON adds the "component" discriminator.
func (t Text) MarshalJSON() ([]byte, error) {
	type alias Text
	return json.Marshal(struct {
		Component string `json:"component"`
		alias
	}{KindText, alias(t)})
}

// Row is a horizontal layout container. Its children are referenced by ID
// via Children (which may be a static list or a template).
type Row struct {
	ID            string        `json:"id"`
	Children      ChildrenSpec  `json:"children"`
	Justify       string        `json:"justify,omitempty"`
	Align         string        `json:"align,omitempty"`
	Accessibility Accessibility `json:"accessibility,omitempty"`
	Weight        *float64      `json:"weight,omitempty"`
}

// Kind implements Component.
func (Row) Kind() string { return KindRow }

// MarshalJSON adds the "component" discriminator.
func (r Row) MarshalJSON() ([]byte, error) {
	type alias Row
	return json.Marshal(struct {
		Component string `json:"component"`
		alias
	}{KindRow, alias(r)})
}

// Column is a vertical layout container. Same children semantics as Row.
type Column struct {
	ID            string        `json:"id"`
	Children      ChildrenSpec  `json:"children"`
	Justify       string        `json:"justify,omitempty"`
	Align         string        `json:"align,omitempty"`
	Accessibility Accessibility `json:"accessibility,omitempty"`
	Weight        *float64      `json:"weight,omitempty"`
}

// Kind implements Component.
func (Column) Kind() string { return KindColumn }

// MarshalJSON adds the "component" discriminator.
func (c Column) MarshalJSON() ([]byte, error) {
	type alias Column
	return json.Marshal(struct {
		Component string `json:"component"`
		alias
	}{KindColumn, alias(c)})
}

// TextField is a text input with optional validation. Value is a Value
// because it is typically a data-model binding.
type TextField struct {
	ID               string        `json:"id"`
	Label            string        `json:"label"`
	Value            Value         `json:"value"`
	TextFieldType    string        `json:"textFieldType,omitempty"`
	ValidationRegexp string        `json:"validationRegexp,omitempty"`
	Accessibility    Accessibility `json:"accessibility,omitempty"`
	Weight           *float64      `json:"weight,omitempty"`
}

// Kind implements Component.
func (TextField) Kind() string { return KindTextField }

// MarshalJSON adds the "component" discriminator.
func (t TextField) MarshalJSON() ([]byte, error) {
	type alias TextField
	return json.Marshal(struct {
		Component string `json:"component"`
		alias
	}{KindTextField, alias(t)})
}

// Modal is an overlay dialog. EntryPointChild is the component that triggers
// the modal (e.g. a Button); ContentChild is the dialog body.
type Modal struct {
	ID              string        `json:"id"`
	EntryPointChild string        `json:"entryPointChild"`
	ContentChild    string        `json:"contentChild"`
	Accessibility   Accessibility `json:"accessibility,omitempty"`
	Weight          *float64      `json:"weight,omitempty"`
}

// Kind implements Component.
func (Modal) Kind() string { return KindModal }

// MarshalJSON adds the "component" discriminator.
func (m Modal) MarshalJSON() ([]byte, error) {
	type alias Modal
	return json.Marshal(struct {
		Component string `json:"component"`
		alias
	}{KindModal, alias(m)})
}

// TabItem is one entry in a Tabs component.
type TabItem struct {
	Title string `json:"title"`
	Child string `json:"child"`
}

// Tabs is a tabbed interface that switches between named child panels.
type Tabs struct {
	ID            string        `json:"id"`
	TabItems      []TabItem     `json:"tabItems"`
	Accessibility Accessibility `json:"accessibility,omitempty"`
	Weight        *float64      `json:"weight,omitempty"`
}

// Kind implements Component.
func (Tabs) Kind() string { return KindTabs }

// MarshalJSON adds the "component" discriminator.
func (t Tabs) MarshalJSON() ([]byte, error) {
	type alias Tabs
	return json.Marshal(struct {
		Component string `json:"component"`
		alias
	}{KindTabs, alias(t)})
}

// List is a scrollable list that supports both static children and template
// expansion against the data model.
type List struct {
	ID            string        `json:"id"`
	Children      ChildrenSpec  `json:"children"`
	Direction     string        `json:"direction,omitempty"`
	Align         string        `json:"align,omitempty"`
	Accessibility Accessibility `json:"accessibility,omitempty"`
	Weight        *float64      `json:"weight,omitempty"`
}

// Kind implements Component.
func (List) Kind() string { return KindList }

// MarshalJSON adds the "component" discriminator.
func (l List) MarshalJSON() ([]byte, error) {
	type alias List
	return json.Marshal(struct {
		Component string `json:"component"`
		alias
	}{KindList, alias(l)})
}

// ErrUnknownComponent is returned by Unmarshal when the "component"
// discriminator does not match any catalog entry a2tea supports.
var ErrUnknownComponent = errors.New("a2tea/component: unknown component type")

// ErrMissingDiscriminator is returned by Unmarshal when the input has no
// "component" field.
var ErrMissingDiscriminator = errors.New("a2tea/component: missing \"component\" discriminator")

// Unmarshal decodes a single A2UI v0.9 component object into the matching
// concrete Component type. The input is one entry from the
// updateComponents.components flat list — Unmarshal does NOT decode the
// surface-level envelope.
//
// Errors are never swallowed: a malformed discriminator, an unknown
// component type, or a malformed payload all return a non-nil error.
func Unmarshal(raw json.RawMessage) (Component, error) {
	if len(raw) == 0 {
		return nil, errors.New("a2tea/component: empty input")
	}
	var head struct {
		Component string `json:"component"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, fmt.Errorf("a2tea/component: decode discriminator: %w", err)
	}
	if head.Component == "" {
		return nil, ErrMissingDiscriminator
	}
	switch head.Component {
	case KindCard:
		var c Card
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("a2tea/component: decode Card: %w", err)
		}
		return c, nil
	case KindButton:
		var c Button
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("a2tea/component: decode Button: %w", err)
		}
		return c, nil
	case KindText:
		var c Text
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("a2tea/component: decode Text: %w", err)
		}
		return c, nil
	case KindRow:
		var c Row
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("a2tea/component: decode Row: %w", err)
		}
		return c, nil
	case KindColumn:
		var c Column
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("a2tea/component: decode Column: %w", err)
		}
		return c, nil
	case KindTextField:
		var c TextField
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("a2tea/component: decode TextField: %w", err)
		}
		return c, nil
	case KindModal:
		var c Modal
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("a2tea/component: decode Modal: %w", err)
		}
		return c, nil
	case KindTabs:
		var c Tabs
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("a2tea/component: decode Tabs: %w", err)
		}
		return c, nil
	case KindList:
		var c List
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("a2tea/component: decode List: %w", err)
		}
		return c, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownComponent, head.Component)
	}
}
