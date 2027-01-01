<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { ApiError, call } from '@/lib/api/client';
import type { ListOut, ListSettings } from '@/lib/api/types.gen';
import { composed } from '@/lib/search';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import { confirm } from '@/ui/dialogs';
import IconButton from '@/ui/IconButton.vue';
import { iconAdd, iconClose } from '@/ui/icons/icons';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import TextField from '@/ui/TextField.vue';
import { useAttempt, useSubmit, useUnsaved } from '../../form';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import PageSection from '../../parts/PageSection.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { useProject } from '../../project';
import ListForms from './ListForms.vue';
import { DEFAULT_RULES, useList, whole as coversAll } from './list';
import ListHead from './ListHead.vue';
import { l } from './words';

const { can, at } = useProject();
const { id, list } = useList();
const router = useRouter();
const path = { list: id };
const may = computed(() => can('list.manage') && !!list.data && coversAll(list.data));

const title = ref('');
const rules = ref<ListSettings>({ ...DEFAULT_RULES });
type Access = 'all' | 'owner' | 'match' | 'both';
/** Whether a column of the list is compared with a detail of the person. */
const compares = (access: string) => access === 'match' || access === 'both';
const accessText = ({ access, property, person_property, several }: ListSettings) =>
    [
        l(`access_${access as Access}`),
        ...(compares(access) ? [property, person_property, several ? l('access_several') : ''] : []),
    ]
        .filter(Boolean)
        .join(' · ');
const whole = useWhole<{ title: string; settings: ListSettings }, ListOut>({
    parts: () => [
        { label: l('title'), of: (x) => x.title },
        { label: l('access'), of: (x) => accessText(x.settings) },
        { label: l('approval'), of: (x) => l(x.settings.approval ? 'approval_yes' : 'approval_no') },
        { label: l('meets'), of: (x) => l(`meets_${x.settings.conflicts as 'newest' | 'review'}`) },
    ],
    values: (x) => ({ title: x.title, settings: x.settings }),
    // As the server keeps it, or a second try would look like the change of somebody else.
    read: () => {
        const { several, ...other } = rules.value;
        const person_property = composed(other.person_property.trim());
        return {
            title: composed(title.value.trim()),
            settings: { ...other, person_property, ...(several && { several }) },
        };
    },
    write(x) {
        title.value = x.title;
        rules.value = x.settings;
    },
    fetch: () => call('GET /api/v1/lists/{list}', { path }),
    send: (values, { revision }) => call('PUT /api/v1/lists/{list}', { path, body: { ...values, revision } }),
});
// Adding a column answers with the whole list; what somebody has changed here meanwhile stays.
watch(
    () => list.data,
    (x) => x && whole.offer(x),
    { immediate: true },
);
let gone = false;
useUnsaved(() => !gone && whole.dirty);

const form = useSubmit(
    ['title', 'access', 'property', 'person_property', 'conflicts'],
    async () => {
        list.set(await whole.save());
        showSnack(l('rules_saved'));
    },
    () =>
        compares(rules.value.access)
            ? {
                  property: rules.value.property ? undefined : l('access_column_needed'),
                  person_property: rules.value.person_property.trim() ? undefined : l('access_detail_needed'),
              }
            : {},
);

const column = ref('');
const attempt = useAttempt(() => list.data);
const adding = useSubmit(
    ['properties'],
    async () => {
        const name = column.value.trim();
        const body = { names: [name] };
        list.set(await call('POST /api/v1/lists/{list}/properties', { path, body, attempt }));
        column.value = '';
        showSnack(l('column_added', { name }));
    },
    () => ({ properties: column.value.trim() ? undefined : l('column_name_needed') }),
);

async function removeColumn(name: string) {
    const drop = (sure: boolean) =>
        call('DELETE /api/v1/lists/{list}/properties/{property}', {
            path: { ...path, property: name },
            query: sure ? { confirm: true } : {},
        });
    const ask = (text: string, sure: boolean, work: () => Promise<unknown>) =>
        confirm({
            title: l('column_remove_title', { name }),
            text,
            confirm: l('column_remove_do'),
            danger: true,
            type: sure ? name : undefined,
            work,
        });
    // The server knows whether anything is in the column. If so, the person hears it and types the name.
    let used = false;
    let done = await ask(l('column_remove_text'), false, async () => {
        try {
            await drop(false);
        } catch (e) {
            used = e instanceof ApiError && e.code === 'property_in_use';
            if (!used) throw e;
        }
    });
    if (done && used) done = await ask(l('column_remove_used'), true, () => drop(true));
    if (!done) return;
    await list.run();
    showSnack(l('column_removed', { name }));
}

async function remove() {
    const { title: name, rows } = list.data!;
    const done = await confirm({
        title: l('list_delete_title', { name }),
        text: l('list_delete_ask', { n: rows ?? 0 }),
        confirm: l('list_delete'),
        danger: true,
        type: rows ? name : undefined,
        work: () => call('DELETE /api/v1/lists/{list}', { path }),
    });
    if (!done) return;
    gone = true;
    await router.replace(at('lists'));
    showSnack(l('list_deleted', { name }));
}
</script>

<template>
    <AsyncView v-slot="{ data }" :of="list">
        <ListHead :list="data" />
        <Banner v-if="!may" class="c-after-head" tone="neutral">{{ l('setup_read') }}</Banner>
        <PageSection :heading="l('columns')" :text="l('setup_columns_text')">
            <ul v-if="data.properties.length" class="c-column-list">
                <li v-for="p in data.properties" :key="p">
                    <span>{{ p }}</span>
                    <IconButton
                        v-if="may"
                        small
                        :icon="iconClose"
                        :label="l('column_remove', { name: p })"
                        @click="removeColumn(p)"
                    />
                </li>
            </ul>
            <p v-else class="ui-muted">{{ l('column_none') }}</p>
            <form v-if="may" class="c-column-new" novalidate @submit.prevent="adding.submit">
                <TextField
                    v-model="column"
                    :label="l('column_new')"
                    :hint="l('column_new_hint')"
                    :error="adding.errors['properties'] ?? adding.failure"
                />
                <Button type="submit" :icon="iconAdd" :busy="adding.busy">{{ l('column_add') }}</Button>
            </form>
        </PageSection>
        <PageSection v-if="can('form.read')" :heading="l('forms')" :text="l('forms_text')">
            <ListForms :list="data" />
        </PageSection>
        <form v-if="may" class="c-sections" novalidate @submit.prevent="form.submit">
            <PageSection :heading="l('setup_title')" :text="l('setup_title_text', { name: data.name })">
                <TextField v-model="title" :label="l('title')" :error="form.errors['title']" />
            </PageSection>
            <PageSection :heading="l('access')" :text="l('access_text')">
                <RadioGroup
                    v-model="rules.access"
                    hide-label
                    :label="l('access')"
                    :options="[
                        { value: 'all', label: l('access_all') },
                        { value: 'owner', label: l('access_owner'), hint: l('access_owner_hint') },
                        { value: 'match', label: l('access_match'), hint: l('access_match_hint') },
                        { value: 'both', label: l('access_both'), hint: l('access_both_hint') },
                    ]"
                />
                <template v-if="compares(rules.access)">
                    <Select
                        v-model="rules.property"
                        :label="l('access_column')"
                        :placeholder="l('column_choose')"
                        :options="data.properties.map((p) => ({ value: p, label: p }))"
                        :error="form.errors['property']"
                    />
                    <TextField
                        v-model="rules.person_property"
                        :label="l('access_detail')"
                        :hint="l('access_detail_hint')"
                        :error="form.errors['person_property']"
                    />
                    <Checkbox
                        :model-value="rules.several ?? false"
                        :label="l('access_several')"
                        :hint="l('access_several_hint')"
                        @update:model-value="rules.several = $event"
                    />
                </template>
            </PageSection>
            <PageSection :heading="l('approval')" :text="l('approval_text')">
                <RadioGroup
                    v-model="rules.approval"
                    hide-label
                    :label="l('approval')"
                    :options="[
                        { value: false, label: l('approval_no') },
                        { value: true, label: l('approval_yes') },
                    ]"
                />
            </PageSection>
            <PageSection :heading="l('meets')" :text="l('meets_text')">
                <RadioGroup
                    v-model="rules.conflicts"
                    hide-label
                    :label="l('meets')"
                    :options="[
                        { value: 'newest', label: l('meets_newest') },
                        { value: 'review', label: l('meets_review') },
                    ]"
                />
                <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
                <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <SaveChanges :label="l('rules_save')" :dirty="whole.dirty" :busy="form.busy" />
                </div>
            </PageSection>
        </form>
        <PageSection v-else :heading="l('access')" :text="l('access_text')">
            <p>{{ l(`access_${data.settings.access as Access}`) }}</p>
            <p v-if="compares(data.settings.access)">
                {{
                    l('access_compared', {
                        column: data.settings.property,
                        detail: data.settings.person_property,
                    })
                }}
                <template v-if="data.settings.several">{{ l('access_several_hint') }}</template>
            </p>
        </PageSection>
        <PageSection v-if="may" :heading="l('list_delete')" :text="l('list_delete_text')">
            <div>
                <Button kind="danger-text" class="c-flush" @click="remove">{{ l('list_delete') }}</Button>
            </div>
        </PageSection>
    </AsyncView>
</template>

<style>
.c-column-list {
    padding: 0;
    list-style: none;
}

.c-column-list > li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8);
    min-block-size: 44px;
    border-block-end: 1px solid var(--kds-color-divider);
    overflow-wrap: anywhere;
}

.c-column-new {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-12);
}

.c-column-new > .ui-field {
    inline-size: 100%;
}
</style>
