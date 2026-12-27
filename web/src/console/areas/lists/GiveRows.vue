<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import type { Person } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Combobox from '@/ui/Combobox.vue';
import Dialog from '@/ui/Dialog.vue';
import { showSnack } from '@/ui/snackbar';
import { useSubmit } from '../../form';
import { people } from './list';
import { l } from './words';

// Gives rows to a person, or takes them back. Mounted while it is on screen.
const props = defineProps<{
    list: string;
    rows: readonly string[];
    team: readonly Person[];
    attempt: Attempt;
}>();
const emit = defineEmits<{ close: []; done: [] }>();

const MOST = 1000;
const NOBODY = 'nobody';
const open = ref(true);
watch(open, () => emit('close'));

const who = ref<string | null>(null);
const options = computed(() => [...people(props.team), { value: NOBODY, label: l('assign_nobody') }]);
const form = useSubmit(
    ['owner'],
    async () => {
        const { changed } = await call('POST /api/v1/lists/{list}/assign', {
            path: { list: props.list },
            body: { rows: [...props.rows], owner: who.value === NOBODY ? '' : who.value! },
            attempt: props.attempt,
        });
        emit('done');
        showSnack(l('assigned', { n: changed }));
        open.value = false;
    },
    () => ({ owner: who.value ? undefined : l('assign_needed') }),
    props.attempt,
);
const tooMany = computed(() => props.rows.length > MOST);
</script>

<template>
    <Dialog v-model:open="open" size="s" :title="l('assign_title', { n: rows.length })">
        <form id="give-rows" class="ui-stack-l" novalidate @submit.prevent="form.submit">
            <p>{{ l('assign_text') }}</p>
            <Combobox
                v-model="who"
                :label="l('assign_who')"
                :options="options"
                :error="form.errors['owner']"
            />
            <Banner v-if="tooMany" tone="warning">{{ l('assign_most', { n: MOST }) }}</Banner>
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <template #actions="{ close }">
            <Button kind="text" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" form="give-rows" :busy="form.busy" :disabled="tooMany">
                {{ l('assign_do') }}
            </Button>
        </template>
    </Dialog>
</template>
