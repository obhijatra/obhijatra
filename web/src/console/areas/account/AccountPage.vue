<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import AppearanceSettings from '@/ui/AppearanceSettings.vue';
import Banner from '@/ui/Banner.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import TextField from '@/ui/TextField.vue';
import { useSubmit, useUnsaved } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { enter, languages, person } from '../../session';
import { t } from '../../words';
import MyKeys from '../programs/MyKeys.vue';
import MyBrowsers from './MyBrowsers.vue';
import MyDevices from './MyDevices.vue';
import MyPassword from './MyPassword.vue';
import MySecondStep from './MySecondStep.vue';

const name = ref(person().name);
const dirty = computed(() => name.value.trim() !== person().name);
useUnsaved(() => dirty.value);

const form = useSubmit(
    ['name'],
    async () => {
        const sent = name.value;
        await enter(await call('PATCH /api/v1/me', { body: { name: sent } }));
        // Somebody may have gone on typing meanwhile.
        if (name.value === sent) name.value = person().name;
        showSnack(t('saved'));
    },
    () => ({ name: name.value.trim() ? undefined : t('name_empty') }),
);
</script>

<template>
    <PageHeader :title="t('account')" :note="person().email" />
    <PageSection :heading="t('about_you')" :text="t('your_name_text')">
        <form class="ui-stack" novalidate @submit.prevent="form.submit">
            <TextField
                v-model="name"
                autocomplete="name"
                :label="t('your_name')"
                :error="form.errors['name']"
            />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <SaveChanges :dirty="dirty" :busy="form.busy" />
            </div>
        </form>
    </PageSection>
    <PageSection :heading="t('appearance')" :text="t('appearance_text')">
        <AppearanceSettings :languages="languages" />
    </PageSection>
    <PageSection :heading="t('password')" :text="t('password_change_text')"><MyPassword /></PageSection>
    <PageSection :heading="t('second_step')" :text="t('second_step_text')"><MySecondStep /></PageSection>
    <PageSection :heading="t('my_devices')" :text="t('my_devices_text')"><MyDevices /></PageSection>
    <MyKeys />
    <PageSection :heading="t('browsers')" :text="t('browsers_text')"><MyBrowsers /></PageSection>
</template>
