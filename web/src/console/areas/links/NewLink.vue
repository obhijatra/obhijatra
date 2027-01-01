<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { snapshot, useSubmit, useUnsaved } from '../../form';
import SaveChanges from '../../parts/SaveChanges.vue';
import { useForm } from '../forms/form';
import { choices, FIELDS, problems } from './choices';
import { fresh } from './link';
import LinkFields from './LinkFields.vue';
import { l } from './words';

// A new link. Everything but its name has a sensible value already.
const context = useForm();
const router = useRouter();
const about = useAsync(choices(context));
const above = computed(() => [...context.above(), { label: l('links'), to: context.at('links') }]);

const name = ref('');
const settings = ref(fresh());
const before = snapshot([name.value, settings.value]);
let made = false;
useUnsaved(() => !made && snapshot([name.value, settings.value]) !== before);

const form = useSubmit(
    FIELDS,
    async (attempt) => {
        const link = await call('POST /api/v1/forms/{form}/links', {
            path: { form: context.form.id },
            body: { name: name.value, settings: settings.value },
            attempt,
        });
        made = true;
        showSnack(l('is_made'));
        await router.replace({ path: context.at('links', link.id), query: { new: '' } });
    },
    () => problems(name.value, settings.value),
);
</script>

<template>
    <PageHeader :title="l('new')" :note="l('new_text')" :above="above" />
    <AsyncView v-slot="{ data }" :of="about">
        <form class="c-sections" novalidate :inert="form.busy" @submit.prevent="form.submit">
            <LinkFields
                v-model:name="name"
                v-model:settings="settings"
                :errors="form.errors"
                :version="data.version"
                :lists="data.lists"
            />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <SaveChanges fresh dirty :busy="form.busy" :label="l('make')" />
                <Button kind="text" :to="context.at('links')">{{ common('cancel') }}</Button>
            </div>
        </form>
    </AsyncView>
</template>
