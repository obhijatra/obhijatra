<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { ApiError, call } from '@/lib/api/client';
import type { PublicLinkOut, PublicLinkPerson } from '@/lib/api/types.gen';
import { formatDateTime } from '@/lib/i18n';
import { errorText } from '@/lib/i18n/errors';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import DataTable from '@/ui/DataTable.vue';
import Dialog from '@/ui/Dialog.vue';
import CodeText from '@/ui/CodeText.vue';
import { confirm } from '@/ui/dialogs';
import { iconCheckCircle, iconDownload, iconMoreVert, iconQrCode2, iconSync } from '@/ui/icons/icons';
import IconButton from '@/ui/IconButton.vue';
import Menu from '@/ui/Menu.vue';
import QrCode from '@/ui/QrCode.vue';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import { useKeyset } from '@/ui/use/keyset';
import { useAttempt } from '../../form';
import { useProject } from '../../project';
import { useQuery } from '../../query';
import { fetchAndSave } from '../../save';
import { t } from '../../words';
import { useForm } from '../forms/form';
import { makePeople } from './link';
import { l } from './words';

// One link for each row of a shared list: who has answered, and the address of each.
const props = defineProps<{ link: PublicLinkOut; may: boolean }>();
const emit = defineEmits<{ changed: [] }>();
const { at, can } = useProject();
const context = useForm();
const { ask, show } = useQuery();
const path = { link: props.link.id };

const only = computed(() => ask('people'));
const people = useKeyset<PublicLinkPerson>(async (after, signal) => {
    const query = { ...(only.value && { state: only.value }), ...(after && { after }) };
    const page = await call('GET /api/v1/links/{link}/people', { path, query, signal });
    return { rows: page.people, next: page.next };
});
watch(only, () => void people.reload());
/** Whoever may look after links may still be kept from the list, or from some of its rows. */
const sees = computed(
    () => can('list.read') && !(people.error instanceof ApiError && people.error.status === 403),
);

const columns = computed(() => [
    {
        key: 'who',
        label: l('person'),
        value: (x: PublicLinkPerson) => x.label || l('row_gone'),
        wrap: true,
        min: '12rem',
    },
    {
        key: 'state',
        label: l('state'),
        value: (x: PublicLinkPerson) =>
            x.answered_at ? l('answered_on', { when: formatDateTime(x.answered_at, 'short') }) : l('waiting'),
        wrap: true,
    },
]);

const failure = ref('');
const making = ref(false);
/** Rows that have come into the list since the last time get a link of their own. */
async function make(quiet = false) {
    making.value = true;
    failure.value = '';
    try {
        const made = await makePeople(props.link.id);
        if (made || !quiet) showSnack(l('links_made', { n: made }));
        if (made) {
            emit('changed');
            await people.reload();
        }
    } catch (e) {
        failure.value = errorText(e);
    } finally {
        making.value = false;
    }
}
onMounted(() => {
    if (sees.value && props.may && !props.link.people) void make(true);
});

const saving = ref(false);
async function save() {
    saving.value = true;
    failure.value = '';
    try {
        await fetchAndSave(`/api/v1/links/${props.link.id}/people/file`);
    } catch (e) {
        failure.value = errorText(e);
    } finally {
        saving.value = false;
    }
}

const shown = ref<PublicLinkPerson>();
const open = computed({ get: () => !!shown.value, set: (on) => on || (shown.value = undefined) });

const items = (x: PublicLinkPerson) => [
    { id: 'address', label: l('person_address'), icon: iconQrCode2 },
    ...(props.may
        ? [
              ...(x.answered_at ? [{ id: 'again', label: l('again') }] : []),
              { id: 'renew', label: l('renew'), danger: true },
          ]
        : []),
];
const attempt = useAttempt(() => people.rows);
async function act(x: PublicLinkPerson, what: string) {
    const who = { ...path, person: x.id };
    const name = x.label;
    if (what === 'address') return (shown.value = x);
    const done = await confirm(
        what === 'again'
            ? {
                  title: l('again_title', { name }),
                  text: l('again_text'),
                  confirm: l('again'),
                  work: () => call('POST /api/v1/links/{link}/people/{person}/again', { path: who, attempt }),
              }
            : {
                  title: l('renew_title', { name }),
                  text: l('renew_text'),
                  confirm: l('renew'),
                  danger: true,
                  work: () => call('POST /api/v1/links/{link}/people/{person}/renew', { path: who, attempt }),
              },
    );
    if (!done) return;
    showSnack(l(what === 'again' ? 'again_done' : 'renew_done'));
    emit('changed');
    await people.reload();
}
</script>

<template>
    <section class="l-people" aria-labelledby="l-people">
        <header class="c-part-head">
            <div>
                <h2 id="l-people" class="ui-title-s">{{ l('people') }}</h2>
                <p class="ui-muted">{{ l('people_text') }}</p>
            </div>
            <div v-if="sees" class="ui-cluster">
                <Button v-if="may" :icon="iconSync" :busy="making" @click="make()">{{
                    l('people_make')
                }}</Button>
                <Button v-if="link.people" :icon="iconDownload" :busy="saving" @click="save">{{
                    l('people_save')
                }}</Button>
            </div>
        </header>
        <Banner v-if="failure" tone="error">{{ failure }}</Banner>
        <Banner v-if="!sees" tone="neutral">{{ l('people_unseen') }}</Banner>
        <DataTable
            v-else
            :label="l('people')"
            :list="people"
            :columns="columns"
            :row-id="(x) => x.id"
            :row-to="
                (x) =>
                    x.submission && can('submission.read')
                        ? at('data', context.form.id, x.submission)
                        : undefined
            "
            :empty-heading="only ? t('nothing_found') : l('people_none')"
            :empty-text="only ? '' : l('people_none_text')"
        >
            <template #filters>
                <Chip
                    v-for="x in ['waiting', 'answered'] as const"
                    :key="x"
                    :pressed="only === x"
                    @click="show({ people: only === x ? '' : x })"
                    >{{ l(x === 'waiting' ? 'waiting' : 'have_answered') }}</Chip
                >
            </template>
            <template #cell-state="{ row, value }">
                <StatusChip v-if="row.answered_at" tone="success" :icon="iconCheckCircle">{{
                    value
                }}</StatusChip>
                <span v-else class="ui-muted">{{ value }}</span>
            </template>
            <template #row-end="{ row }">
                <!-- The address of somebody who is no longer in the list does not work, and has no name. -->
                <Menu v-if="row.label" :items="items(row)" @choose="act(row, $event)">
                    <template #trigger="{ props: trigger }">
                        <IconButton
                            v-bind="trigger"
                            small
                            :icon="iconMoreVert"
                            :label="l('person_more', { name: row.label })"
                        />
                    </template>
                </Menu>
            </template>
        </DataTable>
        <Dialog v-model:open="open" :title="shown?.label ?? ''" size="m">
            <div v-if="shown" class="ui-stack l-person">
                <QrCode :text="shown.url" :label="l('code')" :size="200" />
                <CodeText :text="shown.url" :label="l('address')" />
                <p class="ui-muted">{{ l('person_address_text', { name: shown.label }) }}</p>
            </div>
        </Dialog>
    </section>
</template>

<style>
.l-people {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-16);
    margin-block-end: var(--kds-space-32);
}

.l-person {
    justify-items: start;
}
</style>
