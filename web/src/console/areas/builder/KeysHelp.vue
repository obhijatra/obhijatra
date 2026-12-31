<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Dialog from '@/ui/Dialog.vue';
import { keys } from './keys';
import { b } from './words';

// All the keys at once.
const open = defineModel<boolean>('open', { required: true });

const lines = (): [string, string[]][] => [
    [b('keys_walk'), ['↑', '↓']],
    [b('keys_fold'), ['→', '←']],
    [b('keys_open'), ['Enter']],
    [b('keys_back'), ['Esc']],
    [b('keys_add'), [keys('ctrl', 'Enter')]],
    [b('keys_move'), [keys('alt', '↑'), keys('alt', '↓')]],
    [b('keys_in_out'), [keys('alt', '→'), keys('alt', '←')]],
    [b('keys_select'), [b('key_space')]],
    [b('keys_select_more'), [keys('shift', '↑'), keys('shift', '↓')]],
    [b('keys_select_all'), [keys('ctrl', 'A')]],
    [b('keys_duplicate'), [keys('ctrl', 'D')]],
    [b('keys_clipboard'), [keys('ctrl', 'C'), keys('ctrl', 'X'), keys('ctrl', 'V')]],
    [b('keys_delete'), ['Delete']],
    [b('keys_undo'), [keys('ctrl', 'Z'), keys('ctrl', 'shift', 'Z')]],
];
</script>

<template>
    <Dialog v-model:open="open" :title="b('keys')">
        <dl class="keys-help">
            <div v-for="[what, all] in lines()" :key="what">
                <dt>{{ what }}</dt>
                <dd>
                    <kbd v-for="one in all" :key="one">{{ one }}</kbd>
                </dd>
            </div>
            <div>
                <dt>{{ b('keys_find') }}</dt>
                <dd>{{ b('keys_find_how') }}</dd>
            </div>
        </dl>
    </Dialog>
</template>

<style>
.keys-help > div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-4) var(--kds-space-16);
    padding-block: var(--kds-space-8);
}

.keys-help > div + div {
    border-block-start: 1px solid var(--kds-color-divider);
}

.keys-help dd {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8);
}

.keys-help kbd {
    padding: 2px var(--kds-space-8);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-xs);
    background: var(--kds-color-surface);
    font-family: inherit;
    font-size: var(--kds-type-label-size);
    line-height: 1.4;
}
</style>
