<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { formatDateTime } from '@/lib/i18n/format';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { begin, discardDraft, page } from '../state';
import type { DraftRow } from '../store';
import { w } from '../words';

// Unfinished answers from earlier. Whatever has become of the link, whoever gave them can see and delete them.
const pressed = ref('');
const words = computed(() => {
    if (!page.goesOn) return w('drafts_left_text');
    if (page.stage !== 'problem') return '';
    const { passes, more } = page.problem!;
    const { begun, until } = more;
    if (!begun) return w(passes ? 'drafts_offline' : 'drafts_paused');
    return until ? w('drafts_until', { when: formatDateTime(until) }) : w('drafts_closing');
});

async function go(draft: DraftRow) {
    pressed.value = draft.id;
    await begin(draft);
    pressed.value = '';
}

const discard = (id: string) =>
    confirm({
        title: w('draft_delete_ask'),
        text: w('draft_delete_text'),
        confirm: w('draft_delete'),
        danger: true,
        work: () => discardDraft(id),
    });
</script>

<template>
    <section v-if="page.drafts.length" class="ui-stack">
        <div class="ui-stack-s">
            <h2 class="ui-title">{{ w(page.goesOn ? 'drafts_title' : 'drafts_left_title') }}</h2>
            <p v-if="words">{{ words }}</p>
        </div>
        <ul class="f-rows">
            <li v-for="(d, i) in page.drafts" :key="d.id" class="f-row">
                <span class="f-row-text">{{ w('draft_from', { when: formatDateTime(d.begun) }) }}</span>
                <span class="f-row-actions">
                    <Button
                        v-if="page.goesOn"
                        :kind="i === 0 ? 'filled' : 'tonal'"
                        :busy="page.busy && pressed === d.id"
                        @click="go(d)"
                        >{{ w('draft_go_on') }}</Button
                    >
                    <Button kind="danger-text" @click="discard(d.id)">{{ w('draft_delete') }}</Button>
                </span>
            </li>
        </ul>
    </section>
    <p v-if="page.elsewhere" class="ui-muted">{{ w('draft_elsewhere', { n: page.elsewhere }) }}</p>
</template>
