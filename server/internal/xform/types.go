// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package xform reads ODK XForms and the records made with them. It never evaluates form logic.
// The rules are in contracts/xform-profile.md.
package xform

// Text is wording per language. A form without translations uses the key "".
type Text map[string]string

// Schema is what the server knows about one version of a form.
type Schema struct {
	ID              string   `json:"id"`
	Version         string   `json:"version"`
	Title           string   `json:"title"`
	Languages       []string `json:"languages"`
	DefaultLanguage string   `json:"default_language"`
	// Fields holds groups, repeats and values in the order of the form.
	Fields []Field `json:"fields"`
	// Files names the attachments the form asks for, for example "villages.csv".
	Files    []string     `json:"files"`
	Entities []EntityRule `json:"entities"`
	// EncryptionKey is set when the form asks for ODK's own encryption.
	EncryptionKey string  `json:"encryption_key,omitempty"`
	Sending       Sending `json:"sending"`

	index *index
}

// Sending holds what a form says about sending. A form's settings on this server go before it.
type Sending struct {
	URL string `json:"url,omitempty"`
	// AutoSend and AutoDelete are "true", "false" or empty.
	AutoSend   string `json:"auto_send,omitempty"`
	AutoDelete string `json:"auto_delete,omitempty"`
	// Editable is set when the form lets people change records they have finalised.
	Editable bool `json:"editable,omitempty"`
}

// Kinds of field.
const (
	KindGroup  = "group"
	KindRepeat = "repeat"
	KindValue  = "value"
)

// Field is one node of the form. Path is written without the root: "visit/member/age".
type Field struct {
	Path string `json:"path"`
	// Kind is group, repeat or value.
	Kind string `json:"kind"`
	// Type is the XForms type: string, int, decimal, boolean, date, time, dateTime, geopoint,
	// geotrace, geoshape, binary, barcode, intent. For values answered by a list it is select,
	// select1 or rank.
	Type string `json:"type,omitempty"`
	// Control is input, select, select1, rank, upload, range, trigger, or empty for hidden values.
	Control    string `json:"control,omitempty"`
	Media      string `json:"media,omitempty"`
	Appearance string `json:"appearance,omitempty"`
	ReadOnly   bool   `json:"read_only,omitempty"`
	Required   bool   `json:"required,omitempty"`
	Calculated bool   `json:"calculated,omitempty"`
	// Meta marks preloaded values such as start, end, deviceid, and everything below meta/.
	Meta    bool     `json:"meta,omitempty"`
	Label   Text     `json:"label,omitempty"`
	Hint    Text     `json:"hint,omitempty"`
	Choices []Choice `json:"choices,omitempty"`
	// ChoicesFrom names the attachment or list that holds the choices, when they are not in the form.
	ChoicesFrom string `json:"choices_from,omitempty"`
	// ChoicesCut is set when the choices were left out to keep an answer to the website small.
	ChoicesCut bool `json:"choices_cut,omitempty"`
}

// Choice is one answer of a list.
type Choice struct {
	Value string `json:"value"`
	Label Text   `json:"label"`
}

// EntityRule says how records of this form create or update rows of a shared list.
type EntityRule struct {
	List string `json:"list"`
	// At is the group or repeat that holds the entity's meta block; empty for the whole record.
	At string `json:"at"`
	// SaveTo maps properties of the list to field paths.
	SaveTo map[string]string `json:"save_to"`
	// Create and Update say what a record may ask for at all. Whether it does is for the record to say,
	// because a form can make it depend on answers.
	Create bool `json:"create"`
	Update bool `json:"update"`
}

// Record is one filled-in form.
type Record struct {
	FormID   string
	Version  string
	Instance string
	// Replaces is the instance this one corrects (meta/deprecatedID).
	Replaces string
	// Name is the record's own name (meta/instanceName).
	Name string
	// Data is the record as JSON, section 3 of the profile. Values are map[string]any, []any,
	// string, json.Number.
	Data map[string]any
	// Files lists the file names used as answers.
	Files []string
	// Unknown lists paths the form does not have.
	Unknown  []string
	Flags    []Flag
	Entities []EntityChange
}

// Flag marks a value that a person should look at.
type Flag struct {
	Path string `json:"path"`
	Code string `json:"code"` // type, choice, unknown, missing_file
}

// EntityChange is what one record asks to do to one row of a list.
type EntityChange struct {
	List   string
	ID     string
	Create bool
	Update bool
	// Undeclared means that the record also asks to create or update a row where its form never does. That
	// part is left out above.
	Undeclared bool
	// Base is the version of the row the device had when the record was made. A device that changes a
	// row more than once before it can send counts its own changes too: Trunk is then the version it
	// last had from the server, 0 for a row it made itself, and Branch names its run of changes.
	Base   int64
	Trunk  int64
	Branch string
	Label  string
	Values map[string]string
}

// Change is one difference between two versions of a form.
type Change struct {
	Path  string `json:"path"`
	Level string `json:"level"` // safe, warn, danger
	Code  string `json:"code"`  // added, removed, label, choice_added, choice_removed, type_wider, moved, type, shape
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
}
