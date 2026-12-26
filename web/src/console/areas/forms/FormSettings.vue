<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import { confirm } from '@/ui/dialogs';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import TextField from '@/ui/TextField.vue';
import { snapshot, useSubmit, useUnsaved } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { saveForm, useForm } from './form';
import { f } from './words';

// The form's name, what devices do with its records, and deleting it.
const context = useForm();
const { at, can, project, reload } = useProject();
const active = project.status !== 'archived';
const router = useRouter();
const path = { form: context.form.id };

const taken = () => {
    const { name, settings } = context.form;
    return { name, settings: { ...settings } };
};
const draft = ref(taken());
const dirty = computed(() => snapshot(draft.value) !== snapshot(taken()));
let gone = false;
useUnsaved(() => !gone && dirty.value);

const form = useSubmit(
    ['name', 'settings.keep_sent_days'],
    async () => {
        await saveForm(context, draft.value);
        draft.value = taken();
        showSnack(t('saved'));
    },
    () => ({ name: draft.value.name.trim() ? undefined : f('name_empty') }),
);

const DAYS = [0, 7, 30, 90, 180, 365, 3650];
const days = computed(() =>
    [...new Set([...DAYS, draft.value.settings.keep_sent_days])]
        .sort((a, b) => a - b)
        .map((value) => ({ value, label: value === 3650 ? f('keep_long') : f('keep_days', { n: value }) })),
);

async function remove() {
    const { name, records } = context.form;
    const done = await confirm({
        title: f('delete_title', { name }),
        // Not everybody may know how many records there are.
        text:
            records === null
                ? f('delete_uncounted')
                : f(records ? 'delete_records' : 'delete_empty', { n: records }),
        confirm: f('delete'),
        danger: true,
        ...(records !== 0 && { type: name }),
        work: () => call('DELETE /api/v1/forms/{form}', { path }),
    });
    if (!done) return;
    gone = true;
    void reload();
    await router.push(at('forms'));
    showSnack(f('deleted', { name }));
}
</script>

<template>
    <form novalidate @submit.prevent="form.submit">
        <PageSection :heading="f('name')" :text="f('name_text')">
            <TextField v-model="draft.name" :label="f('name')" :error="form.errors['name']" />
        </PageSection>
        <PageSection :heading="f('sending')" :text="f('sending_text')">
            <Checkbox
                v-model="draft.settings.auto_send"
                :label="f('auto_send')"
                :hint="f('auto_send_text')"
            />
            <Select
                v-model="draft.settings.keep_sent_days"
                :label="f('keep')"
                :hint="f('keep_text')"
                :options="days"
                :error="form.errors['settings.keep_sent_days']"
            />
            <Checkbox
                v-model="draft.settings.allow_edit_sent"
                :label="f('edit_sent')"
                :hint="f('edit_sent_text')"
            />
            <Banner v-if="!active" tone="neutral">{{ errors('project_archived') }}</Banner>
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <Button v-if="active" kind="filled" type="submit" :busy="form.busy">{{
                    common('save')
                }}</Button>
                <span v-if="dirty" class="ui-caption ui-muted">{{ t('not_saved_yet') }}</span>
            </div>
        </PageSection>
    </form>
    <hr v-if="can('form.delete') && active" class="c-line" />
    <PageSection v-if="can('form.delete') && active" :heading="f('delete')" :text="f('delete_text')">
        <div>
            <Button kind="danger-text" class="c-flush" @click="remove">{{ f('delete') }}</Button>
        </div>
    </PageSection>
</template>
