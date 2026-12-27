// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store

const versionFloor = "entities.version_floor"

// VersionFloor is the number above which the versions of rows are counted; see RaiseVersionFloor.
func (t *Tx) VersionFloor() (floor int64, err error) { return floor, t.Setting(versionFloor, &floor) }

// RaiseVersionFloor makes the versions of all rows, new ones too, go on from a number that no device
// can have seen. Call it when the database was put back from a backup: devices may have had versions
// that this database does not know, and the same number must not mean two things. The clock is part of
// it, because the same backup can be put back twice.
func (t *Tx) RaiseVersionFloor(now int64) error {
	floor, err := t.VersionFloor()
	if err != nil {
		return err
	}
	const step, year2026 = 1_000_000, 1_767_225_600_000
	return t.PutSetting(versionFloor, max(floor+step, (now-year2026)/1000), now)
}
