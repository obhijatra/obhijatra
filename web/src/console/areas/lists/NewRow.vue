<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import { useRouter } from 'vue-router';
import type { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import AsyncView from '@/ui/AsyncView.vue';
import Combobox from '@/ui/Combobox.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useProject } from '../../project';
import type { RowDraft } from './draft';
import { people, useList, useTeam } from './list';
import RowForm from './RowForm.vue';
import { l } from './words';

const { at, above } = useProject();
const router = useRouter();
const { id, list } = useList();
const team = useTeam();
const owner = ref<string | null>(null);

async function save(draft: RowDraft, attempt: Attempt) {
    const row = await call('POST /api/v1/lists/{list}/rows', {
        path: { list: id },
        body: { ...draft, ...(owner.value ? { owner: owner.value } : {}) },
        attempt,
    });
    await router.replace(at('lists', id, 'rows', row.id));
    showSnack(l('row_added', { name: row.label }));
}
</script>

<template>
    <AsyncView v-slot="{ data }" :of="list">
        <PageHeader
            :title="l('row_new')"
            :note="l('row_new_text', { list: data.title })"
            :above="[...above('lists'), { label: data.title, to: at('lists', id) }]"
        />
        <RowForm
            v-slot="{ errors }"
            :list="data"
            :button="l('row_add')"
            :cancel="at('lists', id)"
            :save="save"
        >
            <Combobox
                v-if="team.data?.length"
                v-model="owner"
                clearable
                :label="l('owner')"
                :hint="l('owner_text')"
                :placeholder="l('nobody')"
                :options="people(team.data)"
                :error="errors['owner']"
            />
        </RowForm>
    </AsyncView>
</template>
