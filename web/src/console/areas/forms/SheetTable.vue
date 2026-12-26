<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
// A part of a spreadsheet as it looks in Excel: the name of the sheet, the headers and some rows.
defineProps<{ sheet: string; columns: readonly string[]; rows: readonly (readonly string[])[] }>();
</script>

<template>
    <figure class="sheet">
        <figcaption>{{ sheet }}</figcaption>
        <!-- Wider than a phone: the keyboard can scroll it as well. -->
        <div class="sheet-scroll" tabindex="0" role="group" :aria-label="sheet">
            <table>
                <thead>
                    <tr>
                        <th v-for="c in columns" :key="c" scope="col">{{ c }}</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="(row, i) in rows" :key="i">
                        <td v-for="(cell, j) in row" :key="j">{{ cell }}</td>
                    </tr>
                </tbody>
            </table>
        </div>
    </figure>
</template>

<style>
.sheet {
    min-inline-size: 0;
    margin: 0;
}

.sheet-scroll {
    overflow-x: auto;
    border: 1px solid var(--kds-color-outline-variant);
    border-end-start-radius: var(--kds-radius-s);
    border-end-end-radius: var(--kds-radius-s);
    border-start-end-radius: var(--kds-radius-s);
}

.sheet table {
    inline-size: 100%;
    border-collapse: collapse;
    font-size: var(--kds-type-label-size);
    line-height: 1.5;
}

.sheet th,
.sheet td {
    padding: var(--kds-space-4) var(--kds-space-12);
    border: 1px solid var(--kds-color-divider);
    text-align: start;
    vertical-align: top;
}

.sheet :is(tr:first-child > th, tr:last-child > td) {
    border-block-start: 0;
}

.sheet th {
    background: var(--kds-color-surface-container);
    font-weight: var(--kds-weight-strong);
    white-space: nowrap;
}

/* The name of the sheet, drawn as the tab below a spreadsheet. */
.sheet figcaption {
    display: inline-block;
    padding: 2px var(--kds-space-12);
    border: 1px solid var(--kds-color-outline-variant);
    border-block-end: 0;
    border-start-start-radius: var(--kds-radius-s);
    border-start-end-radius: var(--kds-radius-s);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}
</style>
