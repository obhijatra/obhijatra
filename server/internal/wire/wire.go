// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package wire tells the system when a connection counts as dead.
package wire

import (
	"net"
	"time"
)

// GiveUpAfter makes the system end a connection when what was sent over it, or its question for a sign
// of life, stays without any acknowledgement for that long. Left alone, Linux tries for a quarter of an
// hour. Should the system refuse, the connection is still as good as it is everywhere but on Linux: there
// the system decides by itself, and this does nothing.
func GiveUpAfter(c net.Conn, limit time.Duration) {
	for {
		around, ok := c.(interface{ NetConn() net.Conn }) // encryption, or a count of connections
		if !ok {
			break
		}
		c = around.NetConn()
	}
	giveUpAfter(c, limit)
}
