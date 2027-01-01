// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import "github.com/obhijatra/obhijatra/server/internal/data"

// featureRoutes adds the routes of each feature. Every feature has its own file with one function.
func (a *API) featureRoutes(records data.Service) {
	a.formRoutes()
	a.recordRoutes(records)
	a.listRoutes()
	a.messageRoutes()
	a.liveRoutes()
	a.waitingRoutes()
	a.deviceRoutes()
	a.serverRoutes()
	a.backupRoutes()
	a.keyRoutes()
	a.hookRoutes()
	a.openAPIRoutes()
}
