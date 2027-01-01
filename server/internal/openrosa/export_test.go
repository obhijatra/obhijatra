// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa

// Sending counts the records that are coming in now.
func (s *Server) Sending() int { return len(s.sending.all) }

// Large counts the large ones among them.
func (s *Server) Large() int { return len(s.large.all) }
