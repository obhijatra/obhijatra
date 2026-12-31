// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build !linux

package wire

import (
	"net"
	"time"
)

func giveUpAfter(net.Conn, time.Duration) {}
