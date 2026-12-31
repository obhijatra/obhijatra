<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useRoute } from 'vue-router';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { useAsync } from '@/ui/use/async';
import { useRail } from '../../rail';
import { useForm } from '../forms/form';
import BuilderForm from './BuilderForm.vue';
import { openBuilding } from './saving';
import { b } from './words';

// Making and changing a form on the screen. It goes on with the draft; without one it begins with the version that
// ?version= names, or with the one in use.
const context = useForm();
const { version } = useRoute().query;
const state = useAsync((signal) =>
    openBuilding(context, signal, typeof version === 'string' ? version : undefined),
);
useRail();
</script>

<template>
    <AsyncView :of="state" :lines="8">
        <BuilderForm v-if="state.data?.book" :opened="state.data" />
        <template v-else>
            <PageHeader :title="context.form.name" :above="context.above()" />
            <EmptyState :heading="b('no_table')" :text="b('no_table_text')">
                <template #actions>
                    <Button :to="context.at('draft')">{{ b('draft_page') }}</Button>
                </template>
            </EmptyState>
        </template>
    </AsyncView>
</template>
