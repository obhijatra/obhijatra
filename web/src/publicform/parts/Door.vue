<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { formatDateTime } from '@/lib/i18n/format';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { begin, discardDraft, page, store } from '../state';
import { w, whyText } from '../words';
import SumForm from './SumForm.vue';

// What the form is about, and what happens with the answers, before anybody gives one.
const opening = computed(() => page.opening!);
const needsSum = computed(() => page.pass === '' && opening.value.sum !== null);
const pressed = ref('');
const keeps = store !== null && opening.value.keep_drafts;

function go(draft?: (typeof page.drafts)[number]) {
    pressed.value = draft?.id ?? 'new';
    void begin(draft);
}

const discard = (id: string) =>
    confirm({
        title: w('draft_delete_ask'),
        text: w('draft_delete_text'),
        confirm: w('draft_delete'),
        danger: true,
        work: () => discardDraft(id),
    });
/** Whoever has unfinished answers chooses after the sum; everybody else goes straight on to the form. */
const solved = () => !page.drafts.length && go();
</script>

<template>
    <div class="f-door">
        <div class="ui-stack-s">
            <h1 class="ui-headline-l" dir="auto">{{ opening.title }}</h1>
            <p v-if="opening.intro" class="f-text" dir="auto">{{ opening.intro }}</p>
            <p v-if="opening.closes_at" class="ui-muted">
                {{ w('closes_on', { when: formatDateTime(opening.closes_at) }) }}
            </p>
        </div>
        <Banner v-if="page.offline" tone="info">{{ w('offline_copy') }}</Banner>
        <Banner v-if="page.problem" tone="error">{{ whyText(page.problem.code) }}</Banner>
        <SumForm v-if="needsSum" :sum="opening.sum!" @solved="solved" />
        <template v-else>
            <section v-if="page.drafts.length" class="ui-stack">
                <h2 class="ui-title">{{ w('drafts_title') }}</h2>
                <ul class="f-rows">
                    <li v-for="(d, i) in page.drafts" :key="d.id" class="f-row">
                        <span class="f-row-text">{{
                            w('draft_from', { when: formatDateTime(d.begun) })
                        }}</span>
                        <span class="f-row-actions">
                            <Button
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
            <div>
                <Button
                    :kind="page.drafts.length ? 'outlined' : 'filled'"
                    size="l"
                    :busy="page.busy && pressed === 'new'"
                    @click="go()"
                    >{{ w(page.drafts.length ? 'start_new' : 'start') }}</Button
                >
            </div>
        </template>
        <section class="ui-stack-s f-kept">
            <h2 class="ui-title-s">{{ w('kept_title') }}</h2>
            <p>
                {{ w(opening.mode === 'person' ? 'kept_person' : 'kept_nameless', { site: opening.site }) }}
            </p>
            <p v-if="opening.seal?.mode === 'e2ee'">{{ w('kept_locked', { site: opening.site }) }}</p>
            <p>{{ w('kept_not') }}</p>
            <p>{{ w(keeps ? 'kept_drafts' : 'kept_nothing') }}</p>
        </section>
    </div>
</template>
