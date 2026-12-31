// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** What the server says about itself where nothing is encrypted yet (webui.Office in the server). */
export interface Office {
    /** Where the server is once this device knows its certificate. */
    address: string;
    /** What the certificate is called in the settings of a phone. */
    name: string;
}

export type System = 'android' | 'ios' | 'windows' | 'mac' | 'linux';

export function systemOf(agent: string, touchPoints: number): System {
    if (/iPhone|iPad|iPod/.test(agent)) return 'ios';
    // An iPad says that it is a Mac, but a Mac has no touch screen.
    if (/Macintosh/.test(agent)) return touchPoints > 1 ? 'ios' : 'mac';
    if (/Android/.test(agent)) return 'android';
    return /Windows/.test(agent) ? 'windows' : 'linux';
}

/** The settings differ from system to system: how many steps each has, worded as android_1, android_2 and so on. */
export const STEPS: Record<System, number> = { android: 6, ios: 6, windows: 5, mac: 4, linux: 5 };

/**
 * The server where this page was opened, if that is not where it should be. Routers sometimes give a computer another
 * address, and the server's certificate follows.
 */
export function elsewhere(office: Office, here: Pick<Location, 'hostname'>): Office | undefined {
    const at = new URL(office.address);
    if (at.hostname === here.hostname) return undefined;
    at.hostname = here.hostname;
    return { ...office, address: at.origin };
}

/** The same page on the encrypted side, for whoever typed an address or followed a link. */
export function beyond(office: Office, here: Pick<Location, 'pathname' | 'search' | 'hash'>): string {
    return office.address + here.pathname + here.search + here.hash;
}

/** Whether this browser accepts the certificate. It cannot say why it does not, or whether the server answers. */
export async function known(office: Office): Promise<boolean> {
    try {
        await fetch(`${office.address}/healthz`, {
            mode: 'no-cors',
            cache: 'no-store',
            credentials: 'omit',
            signal: AbortSignal.timeout(8000),
        });
        return true;
    } catch {
        return false;
    }
}
