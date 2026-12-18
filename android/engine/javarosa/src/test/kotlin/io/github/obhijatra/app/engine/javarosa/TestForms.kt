// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

/** Small invented forms for the engine tests (CLAUDE.md rule 8: invented data only). */
internal object TestForms {
    /** A required select-one consent question; a name question shown only after "yes". */
    val consent: String = """
        <?xml version="1.0" encoding="UTF-8"?>
        <h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml">
          <h:head>
            <h:title>Invented consent form</h:title>
            <model>
              <instance>
                <data id="obhijatra-invented-consent">
                  <consent/>
                  <name/>
                </data>
              </instance>
              <bind nodeset="/data/consent" type="string" required="true()"/>
              <bind nodeset="/data/name" type="string" relevant="selected(/data/consent, 'yes')"/>
            </model>
          </h:head>
          <h:body>
            <select1 ref="/data/consent">
              <label>Do you agree?</label>
              <item><label>Yes</label><value>yes</value></item>
              <item><label>No</label><value>no</value></item>
            </select1>
            <input ref="/data/name">
              <label>Name</label>
            </input>
          </h:body>
        </h:html>
    """.trimIndent()

    /** The same form with a document type declaration and an entity in front. */
    val consentWithDoctype: String = consent.replaceFirst(
        "<h:html",
        "<!DOCTYPE h:html [<!ENTITY lol \"lol\">]>\n<h:html"
    )

    /**
     * Asks for device details the way the downloaded child-vaccination form does (jr:preload="property"
     * for deviceid and phonenumber), and once more through the property() function.
     */
    val deviceDetails: String = """
        <?xml version="1.0" encoding="UTF-8"?>
        <h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
            xmlns:jr="http://openrosa.org/javarosa">
          <h:head>
            <h:title>Invented device-details form</h:title>
            <model>
              <instance>
                <data id="obhijatra-invented-device-details">
                  <deviceid/>
                  <phonenumber/>
                  <copied/>
                  <name/>
                </data>
              </instance>
              <bind nodeset="/data/deviceid" type="string" jr:preload="property" jr:preloadParams="deviceid"/>
              <bind nodeset="/data/phonenumber" type="string" jr:preload="property" jr:preloadParams="phonenumber"/>
              <bind nodeset="/data/copied" type="string" calculate="property('deviceid')"/>
              <bind nodeset="/data/name" type="string"
                relevant="/data/deviceid = '' and /data/phonenumber = '' and /data/copied = ''"/>
            </model>
          </h:head>
          <h:body>
            <input ref="/data/name">
              <label>Name</label>
            </input>
          </h:body>
        </h:html>
    """.trimIndent()

    /** An invented form whose calculation calls pulldata(), which JavaRosa alone does not provide. */
    val unsupportedFunction: String = """
        <?xml version="1.0" encoding="UTF-8"?>
        <h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml">
          <h:head>
            <h:title>Invented form with an unsupported function</h:title>
            <model>
              <instance>
                <data id="obhijatra-invented-unsupported-function">
                  <looked_up/>
                  <name/>
                </data>
              </instance>
              <bind nodeset="/data/looked_up" type="string" calculate="pulldata('list', 'label', 'key', 'value')"/>
              <bind nodeset="/data/name" type="string"/>
            </model>
          </h:head>
          <h:body>
            <input ref="/data/name">
              <label>Name</label>
            </input>
          </h:body>
        </h:html>
    """.trimIndent()
}
