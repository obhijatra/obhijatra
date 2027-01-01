<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { formatDateTime } from '@/lib/i18n/format';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { begin, page, store, sumHere } from '../state';
import { w, whyText } from '../words';
import Drafts from './Drafts.vue';
import SumForm from './SumForm.vue';

// What the form is about, and what happens with the answers, before anybody gives one.
const opening = computed(() => page.opening!);
const sum = computed(sumHere);
const pressed = ref(false);
const keeps = store !== null && opening.value.keep_drafts;
/** Who it is can stand in the answers that come with the link. */
const whose = computed(() =>
    opening.value.mode === 'person' ? 'kept_person' : page.given.length ? 'kept_given' : 'kept_nameless',
);

async function go() {
    pressed.value = true;
    await begin();
    pressed.value = false;
}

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
        <SumForm v-if="sum" :asked="sum" :solved="solved" />
        <template v-else>
            <Drafts />
            <div>
                <Button
                    :kind="page.drafts.length ? 'outlined' : 'filled'"
                    size="l"
                    :busy="page.busy && pressed"
                    @click="go"
                    >{{ w(page.drafts.length ? 'start_new' : 'start') }}</Button
                >
            </div>
        </template>
        <section class="ui-stack-s f-kept">
            <h2 class="ui-title-s">{{ w('kept_title') }}</h2>
            <p>{{ w(whose, { site: opening.site }) }}</p>
            <div v-if="page.given.length">
                <p>{{ w('given_title') }}</p>
                <ul class="f-given">
                    <li v-for="(g, i) in page.given" :key="i" dir="auto">{{ g.name }}: {{ g.value }}</li>
                </ul>
            </div>
            <p v-if="opening.seal?.mode === 'e2ee'">{{ w('kept_locked', { site: opening.site }) }}</p>
            <p>{{ w('kept_not') }}</p>
            <p>{{ w(keeps ? 'kept_drafts' : 'kept_nothing') }}</p>
        </section>
    </div>
</template>
