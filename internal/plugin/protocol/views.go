package protocol

import "encoding/json"

// KindOpenView opens a declarative plugin view hosted natively by the launcher.
const KindOpenView = "openView"

const (
	ViewLayoutListDetail = "list-detail"
	ViewLayoutSplitIO    = "split-io"
	ViewLayoutCard       = "card"
)

const (
	ViewEventTab      = "tab"
	ViewEventSearch   = "search"
	ViewEventSelect   = "select"
	ViewEventInput    = "input"
	ViewEventDropdown = "dropdown"
	ViewEventAction   = "action"
	ViewEventChange   = "change"
)

const (
	ControlSwitch = "switch"
	ControlSlider = "slider"
	ControlSelect = "select"
	ControlNumber = "number"
	ControlText   = "text"
	ControlSecret = "secret"
	ControlChips  = "chips"
	ControlColor  = "color"
)

type OpenViewAction struct {
	ViewID   string            `json:"viewId"`
	Params   map[string]string `json:"params,omitempty"`
	Detached bool              `json:"detached,omitempty"`
}

// ParseOpenViewAction parses Action.Value for KindOpenView, accepting either a
// plain viewId string or a JSON-encoded OpenViewAction.
func ParseOpenViewAction(value string) OpenViewAction {
	if len(value) > 0 && value[0] == '{' {
		var parsed OpenViewAction
		if json.Unmarshal([]byte(value), &parsed) == nil && parsed.ViewID != "" {
			return parsed
		}
	}
	return OpenViewAction{ViewID: value}
}

type ViewOpenRequest struct {
	SessionID string            `json:"sessionId"`
	ViewID    string            `json:"viewId"`
	Params    map[string]string `json:"params,omitempty"`
}

type ViewEvent struct {
	SessionID string `json:"sessionId"`
	ViewID    string `json:"viewId"`
	Type      string `json:"type"`
	TargetID  string `json:"targetId,omitempty"`
	Value     string `json:"value,omitempty"`
}

type ViewEventResult struct {
	View  *ViewModel `json:"view,omitempty"`
	Close bool       `json:"close,omitempty"`
}

type ViewCloseRequest struct {
	SessionID string `json:"sessionId"`
}

type ViewModel struct {
	ViewID            string         `json:"viewId"`
	Title             string         `json:"title"`
	Subtitle          string         `json:"subtitle,omitempty"`
	Layout            string         `json:"layout"`
	Detachable        bool           `json:"detachable,omitempty"`
	Loading           bool           `json:"loading,omitempty"`
	StatusText        string         `json:"statusText,omitempty"`
	SearchPlaceholder string         `json:"searchPlaceholder,omitempty"`
	SearchValue       string         `json:"searchValue,omitempty"`
	Tabs              []ViewTab      `json:"tabs,omitempty"`
	ActiveTab         string         `json:"activeTab,omitempty"`
	Dropdowns         []ViewDropdown `json:"dropdowns,omitempty"`
	HeaderActions     []ViewButton   `json:"headerActions,omitempty"`
	Items             []ViewListItem `json:"items,omitempty"`
	SelectedItemID    string         `json:"selectedItemId,omitempty"`
	InputLabel             string         `json:"inputLabel,omitempty"`
	InputPlaceholder       string         `json:"inputPlaceholder,omitempty"`
	InputValue             string         `json:"inputValue,omitempty"`
	InlineInputLabel       string         `json:"inlineInputLabel,omitempty"`
	InlineInputPlaceholder string         `json:"inlineInputPlaceholder,omitempty"`
	InlineInputValue       string         `json:"inlineInputValue,omitempty"`
	InlineInputSubmitID    string         `json:"inlineInputSubmitId,omitempty"`
	InlineInputSubmitTitle string         `json:"inlineInputSubmitTitle,omitempty"`
	Blocks                 []ViewBlock    `json:"blocks,omitempty"`
	FooterActions     []ViewButton   `json:"footerActions,omitempty"`
}

type ViewTab struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Badge string `json:"badge,omitempty"`
}

type ViewDropdown struct {
	ID      string   `json:"id"`
	Label   string   `json:"label,omitempty"`
	Value   string   `json:"value"`
	Options []string `json:"options"`
}

type ViewButton struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Icon     string `json:"icon,omitempty"`
	Tone     string `json:"tone,omitempty"`
	Shortcut string `json:"shortcut,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

type ViewListItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Badge    string `json:"badge,omitempty"`
}

type ViewBlock struct {
	Kind       string       `json:"kind"`
	ID         string       `json:"id,omitempty"`
	Title      string       `json:"title,omitempty"`
	Subtitle   string       `json:"subtitle,omitempty"`
	Text       string       `json:"text,omitempty"`
	Muted      string       `json:"muted,omitempty"`
	Tone       string       `json:"tone,omitempty"`
	Selectable bool         `json:"selectable,omitempty"`
	Badges     []string     `json:"badges,omitempty"`
	Buttons    []ViewButton `json:"buttons,omitempty"`
	Columns    int          `json:"columns,omitempty"`   // grid: 1..3
	Collapsed  bool         `json:"collapsed,omitempty"` // collapsible initial state
	Children   []ViewBlock  `json:"children,omitempty"`  // grid / collapsible children
	Control    *ViewControl `json:"control,omitempty"`   // control block
}

type ViewControlOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type ViewControl struct {
	ID          string              `json:"id"`
	Kind        string              `json:"kind"` // switch, slider, select, number, text, chips, color
	Title       string              `json:"title"`
	Description string              `json:"description,omitempty"`
	Disabled    bool                `json:"disabled,omitempty"`
	Span        int                 `json:"span,omitempty"`
	BoolValue   bool                `json:"boolValue,omitempty"`
	NumberValue float64             `json:"numberValue,omitempty"`
	TextValue   string              `json:"textValue,omitempty"`
	Selected    []string            `json:"selected,omitempty"`
	Min         *float64            `json:"min,omitempty"`
	Max         *float64            `json:"max,omitempty"`
	Step        *float64            `json:"step,omitempty"`
	Unit        string              `json:"unit,omitempty"`
	Placeholder string              `json:"placeholder,omitempty"`
	Options     []ViewControlOption `json:"options,omitempty"`
	Swatches    []string            `json:"swatches,omitempty"`
}
