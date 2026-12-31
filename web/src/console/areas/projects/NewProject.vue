<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useId, watch } from 'vue';
import { useRouter } from 'vue-router';
import type { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { useSubmit } from '../../form';
import { t } from '../../words';
import { COLOURS, type ProjectDraft } from './draft';
import ProjectFields from './ProjectFields.vue';

const props = defineProps<{ attempt: Attempt }>();
const emit = defineEmits<{ close: [] }>();
const router = useRouter();
const id = useId();
const open = ref(true);
watch(open, () => emit('close'));

const draft = ref<ProjectDraft>({ name: '', description: '', colour: COLOURS[0] });
const form = useSubmit(
    ['name', 'description'],
    async (attempt) => {
        const made = await call('POST /api/v1/projects', { body: draft.value, attempt });
        await router.replace(`/projects/${made.id}`);
    },
    () => ({ name: draft.value.name.trim() ? undefined : t('project_name_empty') }),
    props.attempt,
);
</script>

<template>
    <Dialog v-model:open="open" :title="t('project_new')" :firm="form.busy">
        <form :id="id" class="ui-stack-l" novalidate :inert="form.busy" @submit.prevent="form.submit">
            <ProjectFields v-model="draft" first :errors="form.errors" />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <template #actions="{ close }">
            <Button kind="text" :disabled="form.busy" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" :form="id" :busy="form.busy">{{ t('project_make') }}</Button>
        </template>
    </Dialog>
</template>
