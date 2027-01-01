// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** A short form in two languages, with a photo. */
export const visitForm = `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
    xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms">
    <h:head><h:title>Home visit</h:title><model>
        <itext>
            <translation lang="English (en)" default="true()">
                <text id="name"><value>Name</value></text>
                <text id="age"><value>Age</value></text>
                <text id="photo"><value>Photo of the house</value></text>
            </translation>
            <translation lang="বাংলা (bn)">
                <text id="name"><value>নাম</value></text>
                <text id="age"><value>বয়স</value></text>
                <text id="photo"><value>বাড়ির ছবি</value></text>
            </translation>
        </itext>
        <instance><data id="home-visit" version="1"><name/><age/><photo/>
            <meta><instanceID/><instanceName/></meta></data></instance>
        <bind nodeset="/data/name" type="string" required="true()"/>
        <bind nodeset="/data/age" type="int"/>
        <bind nodeset="/data/photo" type="binary"/>
        <bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
        <bind nodeset="/data/meta/instanceName" type="string" calculate=" /data/name "/>
    </model></h:head>
    <h:body>
        <input ref="/data/name"><label ref="jr:itext('name')"/></input>
        <input ref="/data/age"><label ref="jr:itext('age')"/></input>
        <upload ref="/data/photo" mediatype="image/*"><label ref="jr:itext('photo')"/></upload>
    </h:body>
</h:html>`;

/** The same form, which begins with the name of the record before. */
export const followingForm = visitForm
    .replace(
        '<bind nodeset="/data/name"',
        `<instance id="__last-saved" src="jr://instance/last-saved"/>
        <setvalue event="odk-instance-first-load" ref="/data/name"
            value=" instance('__last-saved')/data/name "/>
        <bind nodeset="/data/name"`,
    )
    .replaceAll('Home visit', 'Next of the family');

/** A form with a picture, and with villages from a table that comes with it. */
export const villageForm = `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
    xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms">
    <h:head><h:title>Village visit</h:title><model>
        <itext>
            <translation lang="English (en)" default="true()">
                <text id="village"><value>Which village?</value>
                    <value form="image">jr://images/map.png</value></text>
            </translation>
        </itext>
        <instance><data id="village-visit" version="1"><village/><meta><instanceID/></meta></data></instance>
        <instance id="villages" src="jr://file-csv/villages.csv"/>
        <bind nodeset="/data/village" type="string"/>
        <bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
    </model></h:head>
    <h:body>
        <select1 ref="/data/village"><label ref="jr:itext('village')"/>
            <itemset nodeset="instance('villages')/root/item"><value ref="name"/><label ref="label"/></itemset>
        </select1>
    </h:body>
</h:html>`;

/** A form that asks for a photo of the child only when there is one, and for one of the house in any case. */
export const familyForm = `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
    xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms">
    <h:head><h:title>Family</h:title><model>
        <instance><data id="family" version="1"><name/><child/><photo/><house/>
            <meta><instanceID/><instanceName/></meta></data></instance>
        <bind nodeset="/data/name" type="string"/>
        <bind nodeset="/data/child" type="string"/>
        <bind nodeset="/data/photo" type="binary" relevant=" /data/child = 'yes' "/>
        <bind nodeset="/data/house" type="binary"/>
        <bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
        <bind nodeset="/data/meta/instanceName" type="string" calculate=" /data/name "/>
    </model></h:head>
    <h:body>
        <input ref="/data/name"><label>Name</label></input>
        <select1 ref="/data/child"><label>Is there a child?</label>
            <item><label>Yes</label><value>yes</value></item>
            <item><label>No</label><value>no</value></item>
        </select1>
        <upload ref="/data/photo" mediatype="image/*"><label>Photo of the child</label></upload>
        <upload ref="/data/house" mediatype="image/*"><label>Photo of the house</label></upload>
    </h:body>
</h:html>`;

/** A form that wants a photo, a sound and a place, and that notes the device and the person by itself. */
export const pumpForm = `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
    xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms">
    <h:head><h:title>Pump visit</h:title><model>
        <instance><data id="pump-visit" version="1"><name/><photo/><sound/><place/><device/><who/>
            <meta><instanceID/><instanceName/></meta></data></instance>
        <bind nodeset="/data/name" type="string"/>
        <bind nodeset="/data/photo" type="binary"/>
        <bind nodeset="/data/sound" type="binary"/>
        <bind nodeset="/data/place" type="geopoint"/>
        <bind nodeset="/data/device" type="string" jr:preload="property" jr:preloadParams="deviceid"/>
        <bind nodeset="/data/who" type="string" jr:preload="property" jr:preloadParams="username"/>
        <bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
        <bind nodeset="/data/meta/instanceName" type="string" calculate=" /data/name "/>
    </model></h:head>
    <h:body>
        <input ref="/data/name"><label>Name</label></input>
        <upload ref="/data/photo" mediatype="image/*"><label>Photo of the pump</label></upload>
        <upload ref="/data/sound" mediatype="audio/*"><label>How does it sound?</label></upload>
        <input ref="/data/place"><label>Where is it?</label></input>
    </h:body>
</h:html>`;

/**
 * A form for homes that asks for one of the list, and after that for what was said there. With a filter for the list, or a
 * condition for the question, it asks for the village first.
 */
export const homeForm = (id: string, filter = '', relevant = '') => `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
    xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms">
    <h:head><h:title>${id}</h:title><model>
        <instance><data id="${id}" version="1"><village/><home/><said/>
            <meta><instanceID/><instanceName/></meta></data></instance>
        <instance id="homes" src="jr://file-csv/homes.csv"/>
        <bind nodeset="/data/village" type="string"/>
        <bind nodeset="/data/home" type="string" required="true()" ${relevant && `relevant="${relevant}"`}/>
        <bind nodeset="/data/said" type="string"/>
        <bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
        <bind nodeset="/data/meta/instanceName" type="string"
            calculate=" instance('homes')/root/item[name = /data/home ]/label "/>
    </model></h:head>
    <h:body>
        ${(filter || relevant) && '<input ref="/data/village"><label>Village</label></input>'}
        <select1 ref="/data/home"><label>Which home?</label>
            <itemset nodeset="instance('homes')/root/item${filter}"><value ref="name"/><label ref="label"/></itemset>
        </select1>
        <input ref="/data/said"><label>What was said?</label></input>
    </h:body>
</h:html>`;
