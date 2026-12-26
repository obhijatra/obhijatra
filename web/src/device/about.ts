// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** What the server is told about this device: enough to recognise it in a list, and no more. */
export interface AboutDevice {
    os: string;
    model: string;
}

const systems: [RegExp, string][] = [
    [/iPhone OS (\d+)/, 'iOS'],
    [/iPad.*? OS (\d+)/, 'iPadOS'],
    [/Android (\d+)/, 'Android'],
    [/CrOS/, 'ChromeOS'],
    [/Windows/, 'Windows'],
    [/Macintosh/, 'macOS'],
    [/Linux/, 'Linux'],
];

const browsers: [RegExp, string][] = [
    [/(?:Edg|EdgA|EdgiOS)\/(\d+)/, 'Edge'],
    [/SamsungBrowser\/(\d+)/, 'Samsung Internet'],
    [/(?:Firefox|FxiOS)\/(\d+)/, 'Firefox'],
    [/(?:Chrome|CriOS)\/(\d+)/, 'Chrome'],
    [/Version\/(\d+).* Safari\//, 'Safari'],
];

export function aboutDevice(
    agent = navigator.userAgent,
    touchPoints = navigator.maxTouchPoints,
): AboutDevice {
    // iPads call themselves Macs; no Mac has a touch screen.
    if (/Macintosh/.test(agent) && touchPoints > 1) return { os: 'iPadOS', model: find(browsers, agent) };
    return { os: find(systems, agent), model: find(browsers, agent) };
}

function find(list: [RegExp, string][], agent: string): string {
    for (const [pattern, name] of list) {
        const m = pattern.exec(agent);
        if (m) return m[1] ? `${name} ${m[1]}` : name;
    }
    return 'unknown';
}
