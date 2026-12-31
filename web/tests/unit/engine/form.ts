// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** Small forms for tests about one thing, where a whole file in conformance/forms would hide it. */

interface Parts {
    /** Elements of the main instance. */
    readonly data: string;
    readonly binds?: string;
    readonly body: string;
    /** More of the model: translations and lists. */
    readonly model?: string;
    readonly style?: string;
    readonly version?: string;
}

export function form({ data, binds = '', body, model = '', style = '', version = '1' }: Parts): string {
    return `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:jr="http://openrosa.org/javarosa" xmlns:odk="http://www.opendatakit.org/xforms" xmlns:orx="http://openrosa.org/xforms">
<h:head><h:title>Test</h:title><model>
<instance><data id="test" version="${version}">${data}</data></instance>${model}
${binds}<bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
</model></h:head><h:body${style && ` class="${style}"`}>${body}</h:body></h:html>`;
}

export const META = '<meta><instanceID/></meta>';

export function input(name: string, label = name): string {
    return `<input ref="/data/${name}"><label>${label}</label></input>`;
}

export function photo(name: string): string {
    return `<upload ref="/data/${name}" mediatype="image/*"><label>${name}</label></upload>`;
}
