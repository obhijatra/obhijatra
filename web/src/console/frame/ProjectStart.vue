<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onMounted } from 'vue';
import { useRouter } from 'vue-router';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconEditNote } from '@/ui/icons/icons';
import { tabs } from '../areas';
import { useProject } from '../project';
import { t } from '../words';

// The bare address of a project opens the first tab the person may see. Somebody who only fills in
// forms sees none, and is told where to do that.
const { project, can, at } = useProject();
const router = useRouter();
const first = tabs.find((x) => can(x.needs));
onMounted(() => first && void router.replace(at(first.path)));
</script>

<template>
    <EmptyState
        v-if="!first"
        :icon="iconEditNote"
        :heading="t(can('submission.create') ? 'project_collect' : 'project_nothing')"
        :text="
            t(can('submission.create') ? 'project_collect_text' : 'project_nothing_text', {
                name: project.name,
            })
        "
    >
        <template v-if="can('submission.create')" #actions>
            <Button kind="filled" href="/collect/">{{ t('collect_open') }}</Button>
        </template>
    </EmptyState>
</template>
