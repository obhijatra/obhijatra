<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { ListImportOut, ListImportProblem, ListImportRow } from '@/lib/api/types.gen';
import DataTable from '@/ui/DataTable.vue';
import Stat from '@/ui/Stat.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { columnName } from './list';
import { l } from './words';

// What an import would do: how many rows, the first of them with their changes, and the lines that
// cannot be used.
const props = defineProps<{ result: ListImportOut }>();

const preview = computed(() => [
    { key: 'label', label: l('row_name'), value: (r: ListImportRow) => r.label, wrap: true, min: '10rem' },
    {
        key: 'what',
        label: l('import_kind'),
        value: (r: ListImportRow) => l(r.new ? 'import_is_new' : 'import_is_changed'),
    },
    { key: 'changes', label: l('import_changes'), value: changes, wrap: true, min: '16rem' },
    { key: 'line', label: l('import_line'), value: (r: ListImportRow) => r.line, number: true },
]);

/** The name of a new row stands in the first column already. */
function changes(r: ListImportRow): string {
    return r.changes
        .filter((c) => !(r.new && c.property === 'label'))
        .map((c) =>
            r.new
                ? l('import_set', { column: c.property, after: c.after })
                : l('import_change', {
                      column: columnName(c.property),
                      before: c.before || l('blank'),
                      after: c.after || l('blank'),
                  }),
        )
        .join('; ');
}

const problems = computed(() => [
    { key: 'line', label: l('import_line'), value: (x: ListImportProblem) => x.line, number: true },
    {
        key: 'column',
        label: l('column'),
        value: (x: ListImportProblem) => (x.column === '__id' ? l('import_id') : columnName(x.column)),
    },
    { key: 'code', label: l('import_problem'), value: wording, wrap: true, min: '16rem' },
]);

function wording(x: ListImportProblem): string {
    const key = `line_${x.code}`;
    return l.has(key) ? l(key) : l('line_other');
}
</script>

<template>
    <dl class="ui-stats">
        <Stat :label="l('import_new')" :value="result.created" />
        <Stat :label="l('import_changed')" :value="result.updated" />
        <Stat :label="l('import_same')" :value="result.unchanged" />
        <Stat :label="l('import_refused')" :value="result.refused" />
    </dl>
    <section v-if="result.problems.length" class="ui-stack-s">
        <h3 class="ui-title-s">{{ l('import_problems') }}</h3>
        <p class="ui-muted ui-prose">
            {{ l('import_problems_text') }}
            <template v-if="result.refused > result.problems.length">
                {{ l('import_problems_first', { n: result.problems.length }) }}
            </template>
        </p>
        <DataTable
            :label="l('import_problems')"
            :list="{ rows: result.problems }"
            :columns="problems"
            :row-id="(x) => `${x.line} ${x.code}`"
        />
    </section>
    <section v-if="result.preview.length" class="ui-stack-s">
        <h3 class="ui-title-s">{{ l('import_preview') }}</h3>
        <DataTable
            :label="l('import_preview')"
            :list="{ rows: result.preview }"
            :columns="preview"
            :row-id="(r) => String(r.line)"
        >
            <template #cell-what="{ row, value }">
                <StatusChip :tone="row.new ? 'success' : 'info'">{{ value }}</StatusChip>
            </template>
        </DataTable>
    </section>
</template>
