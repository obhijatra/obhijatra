<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import { common, locale } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { useAsync } from '@/ui/use/async';
import { useSubmit, useUnsaved } from '../../form';
import { t } from '../../words';
import { checkLines, type Detail, fromLines, type PersonDraft } from './draft';
import PersonDetails from './PersonDetails.vue';
import PersonFields from './PersonFields.vue';
import RoleFields from './RoleFields.vue';
import { giftOut, newGift } from './roles';
import { p } from './words';

const router = useRouter();
const roles = useAsync((signal) => call('GET /api/v1/roles', { signal }));
const choices = computed(() => (roles.data?.roles ?? []).filter((r) => r.scope === 'site'));

const draft = ref<PersonDraft>({ name: '', email: '', language: locale.value });
const lines = ref<Detail[]>([]);
const gift = ref(newGift());

let done = false;
useUnsaved(() => !done && draft.value.name.trim() !== '');

const form = useSubmit(
    ['name', 'email', 'details', 'role', 'expires_at'],
    async (attempt) => {
        const role = choices.value.find((r) => r.id === gift.value.role);
        const made = await call('POST /api/v1/people', {
            body: {
                ...draft.value,
                properties: fromLines(lines.value),
                roles: role ? [giftOut(gift.value, role)] : [],
            },
            attempt,
        });
        done = true;
        await router.replace(`/people/${made.id}?added`);
    },
    () => ({
        name: draft.value.name.trim() ? undefined : p('name_empty'),
        details: checkLines(lines.value),
    }),
);
</script>

<template>
    <PageHeader
        :title="p('add')"
        :note="p('add_site_text')"
        :above="[{ label: t('people'), to: '/people' }]"
    />
    <AsyncView :of="roles" :lines="8">
        <form class="c-form" novalidate :inert="form.busy" @submit.prevent="form.submit">
            <PersonFields v-model="draft" :errors="form.errors" />
            <hr class="c-line" />
            <RoleFields v-model="gift" optional :roles="choices" :errors="form.errors" :details="{}" />
            <hr class="c-line" />
            <PersonDetails v-model="lines" :error="form.errors['details']" />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <Button kind="filled" type="submit" :busy="form.busy">{{ p('add_do') }}</Button>
                <Button kind="text" to="/people">{{ common('cancel') }}</Button>
            </div>
        </form>
    </AsyncView>
</template>
