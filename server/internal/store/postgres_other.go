// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build !linux

package store

import (
	"net"
	"time"
)

// giveUpAfter exists only on Linux. Elsewhere the system decides itself when a connection is dead.
func giveUpAfter(*net.TCPConn, time.Duration) {}
