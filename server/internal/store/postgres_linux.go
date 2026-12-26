// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

import (
	"net"
	"syscall"
	"time"
)

// tcpUserTimeout is TCP_USER_TIMEOUT. The syscall package has it only for some processors, and the
// number is the same on all of them.
const tcpUserTimeout = 0x12

// giveUpAfter makes the system end a connection when what was sent over it, or its question for a sign
// of life, stays without any acknowledgement for that long. Should the system refuse, the connection
// is still as good as it is everywhere but on Linux.
func giveUpAfter(c *net.TCPConn, limit time.Duration) {
	raw, err := c.SyscallConn()
	if err != nil {
		return
	}
	_ = raw.Control(func(fd uintptr) {
		_ = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpUserTimeout, int(limit.Milliseconds()))
	})
}
