// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package live

import (
	"slices"

	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Times of a quiz, in milliseconds (contracts/live-v1.md, section 3).
const (
	mostPoints = 1000
	// slowNetwork is how much of the server's own measure a page can take off.
	slowNetwork = 1500
	// lateAnswer is how long after the end an answer to a question of a quiz still counts.
	lateAnswer = 2000
	// lateGrace is the same for everything else.
	lateGrace = 30_000
)

// timeUsed returns the time a participant used, from what their page says and what the server measured.
func timeUsed(said, measured, allowed int64) int64 {
	return min(max(said, measured-slowNetwork, 0), max(measured, 0), allowed)
}

// points returns what a right answer gives.
func points(speed bool, used, allowed int64) int64 {
	if !speed {
		return mostPoints
	}
	// 1000 - 500 × used ÷ allowed, rounded half up, in whole numbers.
	return (2*(mostPoints*allowed-mostPoints/2*used) + allowed) / (2 * allowed)
}

// right reports whether exactly the correct options were chosen.
func right(correct, chosen []string) bool {
	return len(correct) == len(chosen) && !slices.ContainsFunc(correct, func(o string) bool { return !slices.Contains(chosen, o) })
}

// places gives those with equal points and equal time the same place. The standings are in order.
func places(all []store.LiveStanding) []int {
	out := make([]int, len(all))
	for i, s := range all {
		out[i] = i + 1
		if i > 0 && s.Points == all[i-1].Points && s.Used == all[i-1].Used {
			out[i] = out[i-1]
		}
	}
	return out
}
