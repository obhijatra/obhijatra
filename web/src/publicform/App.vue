<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, watchEffect } from 'vue';
import type { Draft, Finished } from '@/engine/types';
import { OpenForm } from '@/fill';
import { whereNow } from '@/fill/controls/whereabouts';
import { common, LOCALES, locale, setLocale } from '@/lib/i18n';
import { formatDateTime } from '@/lib/i18n/format';
import Button from '@/ui/Button.vue';
import { iconCheckCircle, iconLinkOff, iconSchedule, iconWifi } from '@/ui/icons/icons';
import PageOverlays from '@/ui/PageOverlays.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import Spinner from '@/ui/Spinner.vue';
import Door from './parts/Door.vue';
import Drafts from './parts/Drafts.vue';
import FollowLink from './parts/FollowLink.vue';
import Notice from './parts/Notice.vue';
import Thanks from './parts/Thanks.vue';
import Waiting from './parts/Waiting.vue';
import { discardDraft, finish, leave, look, opened, outbox, page, saveDraft, store } from './state';
import { useAnotherTry } from './another';
import { w, whyText } from './words';

const NAMES = { en: 'English', bn: 'বাংলা' };
const task = computed(() => page.task);
const options = computed(
    () => task.value && { ...task.value.options, location: () => whereNow().catch(() => null) },
);
/** Unfinished answers are kept only where the office allows it and the browser can. */
const keeps = computed(() => store !== null && page.opening?.keep_drafts === true);

watchEffect(() => {
    const { title, site } = page.opening ?? {};
    document.title = [title, site || common('product_name')].filter(Boolean).join(' · ');
});

// A link that opens in a minute, and a server that cannot be reached, are looked up again without a press.
useAnotherTry(
    () => (page.stage === 'problem' ? page.problem : null),
    () => void look(),
);
const early = computed(() => page.problem?.more.opens_at ?? 0);
const icon = computed(() =>
    early.value ? iconSchedule : page.problem?.status === 0 ? iconWifi : iconLinkOff,
);
const answered = computed(() => {
    const { mode, answered: used } = page.opening!;
    if (!used && outbox.view.parcels.some((p) => p.state === 'waiting' || p.state === 'sending'))
        return 'answered_waits';
    return mode === 'person' ? 'answered_person' : 'answered_once';
});
/** What another look cannot change. */
const final = computed(() => ['not_secure', 'old_browser'].includes(page.problem?.code ?? ''));

/** Answers that only this page has are lost with it. */
const closing = (e: BeforeUnloadEvent) => outbox?.wouldLose && e.preventDefault();
addEventListener('beforeunload', closing);
onBeforeUnmount(() => removeEventListener('beforeunload', closing));
</script>

<template>
    <OpenForm
        v-if="page.stage === 'filling' && task && options"
        :key="task.id"
        :source="task.source"
        :options="options"
        :note="page.opening?.site"
        purpose="public"
        :max-file-bytes="page.opening?.limits.file"
        :on-save="keeps ? (d: Draft) => saveDraft(d) : undefined"
        :on-finalise="(r: Finished) => finish(r)"
        :on-discard="keeps ? () => discardDraft(task!.id) : undefined"
        @opened="opened"
        @leave="leave"
    >
        <template #finished><Thanks /></template>
    </OpenForm>
    <div v-else class="f-page">
        <header class="f-head">
            <p class="f-site" dir="auto">{{ page.opening?.site }}</p>
            <SegmentedControl
                :label="common('language')"
                :options="LOCALES.map((l) => ({ value: l, label: NAMES[l] }))"
                :model-value="locale"
                @update:model-value="$event && setLocale($event)"
            />
        </header>
        <main id="main" class="f-main" tabindex="-1">
            <Door v-if="page.stage === 'door'" />
            <Notice v-else-if="page.stage === 'none'" :icon="iconLinkOff" :heading="w('title_none')">
                {{ w('text_none') }}
            </Notice>
            <Notice
                v-else-if="page.stage === 'problem' && page.problem"
                :icon="icon"
                :heading="w('title_problem')"
                role="alert"
            >
                {{ whyText(page.problem.code) }}
                <template v-if="early">{{ w('opens_on', { when: formatDateTime(early) }) }}</template>
                <template v-if="!final" #actions>
                    <Button kind="tonal" :busy="page.looking" @click="look">{{ common('try_again') }}</Button>
                </template>
            </Notice>
            <template v-else-if="page.stage === 'answered' && page.opening">
                <Notice :icon="iconCheckCircle" :heading="w('answered_title')">
                    {{ w(answered) }}
                    <template v-if="page.opening.follow" #actions>
                        <FollowLink :to="page.opening.follow" />
                    </template>
                </Notice>
            </template>
            <div v-else class="f-looking" role="status">
                <Spinner />
                <p>{{ w('looking') }}</p>
            </div>
            <Drafts v-if="page.stage === 'problem' || page.stage === 'answered'" />
            <Waiting v-if="outbox && page.stage !== 'looking'" />
        </main>
    </div>
    <PageOverlays />
</template>
