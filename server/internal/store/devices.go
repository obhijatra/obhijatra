// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

// ActiveDevices counts a person's connected devices.
func (t *Tx) ActiveDevices(account string) (int, error) {
	var n int
	err := t.Row(`SELECT COUNT(*) FROM devices WHERE account_id = ? AND status = 'active'`, []any{account}, &n)
	return n, err
}
