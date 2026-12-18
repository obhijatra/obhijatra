// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.javarosa.core.services.IPropertyManager
import org.javarosa.core.services.properties.IPropertyRules

/**
 * Device details for forms (Wave 1 step 1): none. A form that asks for one, through
 * jr:preload="property" (for example deviceid or phonenumber) or the property() function, gets an
 * empty value. Without this, JavaRosa's default property manager needs a storage factory, which
 * Obhijatra does not set, and opening such a form fails. Installed by JavaRosaFormEngine, inside
 * EngineDispatcher, before any form is parsed. Real values, if ever wanted, come with S-18-2.
 */
internal object NoDeviceProperties : IPropertyManager {
    override fun getProperty(propertyName: String?): List<String>? = null

    override fun setProperty(propertyName: String?, propertyValue: String?) = Unit

    override fun setProperty(propertyName: String?, propertyValue: List<String>?) = Unit

    /** An empty text, not null: property() then gives "" and a preload stores no value. */
    override fun getSingularProperty(propertyName: String?): String = ""

    override fun addRules(rules: IPropertyRules?) = Unit

    override fun getRules(): List<IPropertyRules> = emptyList()
}
