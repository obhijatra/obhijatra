// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

export function areas(): string[];
export function compare(area: string, en: Record<string, unknown>, bn: Record<string, unknown>): string[];
export type ServerCode = { area: string; code: string; path: string };
export function repeated(text: string): string[];
export function codesIn(source: string, path: string): ServerCode[];
export function serverCodes(): Map<string, ServerCode>;
export function check(): string[];
export function drafts(): { area: string; key: string; text: string }[];
