<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue';
import { formatList } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Select from '@/ui/Select.vue';
import type { Attached } from '../../forms/save';
import { isName } from '../model/names';
import type { Item } from '../model/outline';
import { useCells } from '../question/opened';
import { withParameter } from '../question/parameters';
import { useSession } from '../session';
import { columnsFor, headersOf, isText, USUAL } from '../tables';
import { parameterName } from '../typeWords';
import { c } from '../words';

// Asks which columns of a table hold the code and the wording of the choices, unless they have the usual names. With
// a column that is not there the form does not open.
const props = defineProps<{ item: Item; file: Attached }>();
const session = useSession();
const cells = useCells(() => props.item);

const headers = shallowRef<readonly string[]>([]);
watch(
    () => props.file,
    async (file) => {
        const content = isText(file.name) && (await session.contentOf(file.name).catch(() => null));
        const names = content ? await headersOf(content).catch(() => []) : [];
        if (file === props.file) headers.value = names;
    },
    { immediate: true },
);

const text = computed(() => cells.text('parameters'));
const fields = computed(() => columnsFor(text.value));
const missing = computed(() => fields.value.some(({ column }) => !headers.value.includes(column)));
const options = computed(() => headers.value.filter(isName).map((name) => ({ value: name, label: name })));
/** A formula cannot name them. */
const unfit = computed(() => headers.value.filter((name) => !isName(name)));

const write = (key: 'value' | 'label', column: string) =>
    cells.write('parameters', withParameter(text.value, key, column === USUAL[key] ? '' : column));
</script>

<template>
    <div v-if="headers.length && (missing || fields.some(({ own }) => own))" class="ui-stack-s">
        <Banner v-if="missing" tone="warning">
            {{ c('file_columns') }}
            <template v-if="unfit.length">{{
                c('file_columns_unfit', { columns: formatList(unfit) })
            }}</template>
        </Banner>
        <Select
            v-for="{ key, column } in fields"
            :key="key"
            :label="parameterName(key)"
            :options="options"
            :placeholder="c('file_columns_choose')"
            :model-value="headers.includes(column) ? column : undefined"
            @update:model-value="write(key, $event ?? '')"
        />
    </div>
</template>
