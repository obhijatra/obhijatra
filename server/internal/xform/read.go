// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package xform

import "errors"

// ErrForm wraps every reason for refusing a form; the text after it is a code from the profile.
var ErrForm = errors.New("form refused")

// ErrRecord wraps every reason why a record cannot be read against its form.
var ErrRecord = errors.New("record refused")

var errTodo = errors.New("not built yet")

// Parse reads a form.
func Parse(form []byte) (*Schema, error) { return nil, errTodo }

// Read reads a record made with this version of the form.
func (s *Schema) Read(record []byte) (*Record, error) { return nil, errTodo }

// Compare lists what changed from old to new.
func Compare(old, new *Schema) []Change { return nil }
