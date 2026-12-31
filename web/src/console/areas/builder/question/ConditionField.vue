<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { Item } from '../model/outline';
import RuleField from '../RuleField.vue';
import { q } from '../words';
import WordingField from './WordingField.vue';

// When a question is shown, or which answers it takes and what people read otherwise.
defineProps<{ item: Item; column: 'relevant' | 'constraint' }>();
</script>

<template>
    <RuleField :id="item.id" :column="column" :label="q(`set_${column}`)" />
    <WordingField
        v-if="column === 'constraint'"
        :item="item"
        column="constraint_message"
        :label="q('set_constraint_message')"
    />
</template>
