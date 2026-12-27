<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { ListForm, ListOut } from '@/lib/api/types.gen';
import Anchor from '@/ui/Anchor.vue';
import { useProject } from '../../project';
import { l } from './words';

// The forms that use a list, and what each does with it.
defineProps<{ list: ListOut }>();
const { at } = useProject();
const does = (f: ListForm) => l(f.reads && f.writes ? 'form_both' : f.writes ? 'form_writes' : 'form_reads');
</script>

<template>
    <ul v-if="list.forms.length" class="c-column-list">
        <li v-for="f in list.forms" :key="f.id">
            <Anchor :to="at('forms', f.id)">{{ f.name }}</Anchor>
            <span class="ui-muted">{{ does(f) }}</span>
        </li>
    </ul>
    <p v-else class="ui-muted">{{ l('forms_none', { name: list.name }) }}</p>
</template>
