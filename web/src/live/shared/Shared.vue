<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, shallowRef } from 'vue';
import { ApiError, send } from '@/lib/api/client';
import type { LiveInteraction, LiveItem, LivePart, LiveTotals } from '@/lib/api/types.gen';
import { errorText, formatDate, formatNumber, suggestLocale } from '@/lib/i18n';
import { common } from '@/lib/i18n/common';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import Icon from '@/ui/Icon.vue';
import { iconPrint } from '@/ui/icons/icons';
import Spinner from '@/ui/Spinner.vue';
import { moveFocusTo } from '@/ui/use/focus';
import { kindIcon, kindName } from '@/polls/kinds';
import Results from '@/polls/results/Results.vue';
import { pictureUrl } from '@/polls/room';
import { hostLanguage, theirs, w } from '@/polls/words';
import TextLine from './TextLine.vue';
import { r } from './words';

// The results of a session for people who have a link to them, until it ends. Nobody can answer here.
interface Shared {
    name: string;
    place: string;
    language: string;
    min_shown: number;
    opens_at: number;
    ended_at: number;
    joined: number;
    ends_at: number;
    polls: (LiveInteraction & { items?: LiveItem[]; more?: boolean })[];
}
const [session = '', token = ''] = location.hash.slice(1).split('.');
addEventListener('hashchange', () => location.reload());

const shared = shallowRef<Shared>();
const failed = shallowRef('');
const over = shallowRef(false);
const busy = shallowRef(false);
/** Goes up with each answer, so that the same failure is said again. */
const round = shallowRef(0);
const page = () =>
    over.value ? 'over' : failed.value ? 'failed' : shared.value?.polls.length ? 'polls' : 'none';
/** The button that asks again stays until there is an answer. */
async function again() {
    const before = page();
    await fetchIt();
    // Another page stands there, without that button.
    if (page() !== before) await moveFocusTo(() => document.querySelector<HTMLElement>('h1'));
}
async function fetchIt() {
    busy.value = true;
    try {
        const answer = await send('GET', `/live/v1/s/${session}/results`, {
            headers: { Authorization: `Live ${token}` },
            cache: 'no-store',
        });
        const all = (await answer.json()) as Shared;
        await suggestLocale(all.language);
        hostLanguage.value = all.language;
        shared.value = all;
        failed.value = '';
        document.title = `${all.name} · ${common('product_name')}`;
    } catch (e) {
        if (e instanceof ApiError && e.status === 404) over.value = true;
        else failed.value = errorText(e);
    } finally {
        busy.value = false;
        round.value++;
    }
}
document.title = `${r('title')} · ${common('product_name')}`;
if (/^[0-9a-f-]{36}$/.test(session) && token.length > 20) void fetchIt();
else over.value = true;

const about = computed(() => {
    const s = shared.value!;
    const at = s.ended_at || s.opens_at;
    return [s.place, at ? r('held', { date: formatDate(at) }) : '', r('joined', { n: s.joined })]
        .filter(Boolean)
        .join(' · ');
});
type Poll = Shared['polls'][number];
const listed = (p: Poll) => ['text', 'ideas', 'questions'].includes(p.kind);

interface Question {
    id: string;
    kind: string;
    title: string;
    picture?: string | undefined;
    content: LivePart | LiveInteraction['content'];
    totals: LiveTotals;
}
/** The questions of a quiz or a survey; any other poll is one by itself. */
const questions = (p: Poll): Question[] =>
    p.kind === 'quiz' || p.kind === 'survey'
        ? (p.content.parts ?? []).map((q) => ({
              id: q.id,
              kind: q.kind || 'quiz',
              title: q.title,
              picture: q.picture,
              content: q,
              totals: p.totals?.parts?.[q.id] ?? { people: 0 },
          }))
        : [{ id: '', kind: p.kind, title: '', content: p.content, totals: p.totals! }];
/** What a text is about: its topic, or the group into which the organisers have put it. */
const label = (p: Poll, i: LiveItem) =>
    [...(p.content.labels ?? []), ...(p.content.groups ?? [])].find((l) => l.id === (i.label || i.group))
        ?.name;
const print = () => window.print();
</script>

<template>
    <main id="main" class="p-main p-shared">
        <p class="ui-visually-hidden" role="status">{{ busy ? common('loading') : '' }}</p>
        <div v-if="over" class="ui-stack">
            <h1>{{ r('over') }}</h1>
            <p>{{ r('over_text') }}</p>
        </div>
        <div v-else-if="failed" class="ui-stack">
            <h1>{{ r('failed') }}</h1>
            <p :key="round" role="alert">{{ failed }}</p>
            <p>
                <Button kind="filled" :busy="busy" @click="again">{{ common('try_again') }}</Button>
            </p>
        </div>
        <div v-else-if="!shared" class="p-starting"><Spinner /></div>
        <template v-else>
            <header class="ui-stack-s">
                <h1 dir="auto" :lang="theirs">{{ shared.name }}</h1>
                <p class="ui-muted" dir="auto">{{ about }}</p>
            </header>
            <EmptyState v-if="!shared.polls.length" :heading="r('none')" :text="r('none_text')">
                <template #actions
                    ><Button :busy="busy" @click="again">{{ r('look') }}</Button></template
                >
            </EmptyState>
            <article v-for="p in shared.polls" :key="p.id" class="p-poll" :aria-labelledby="`t-${p.id}`">
                <header>
                    <p class="p-poll-kind">
                        <Icon :icon="kindIcon(p.kind)" size="s" />
                        <span>{{ kindName(p.kind) }}</span>
                        <span v-if="!listed(p)" class="p-poll-note">{{
                            w('people_answered', { n: p.totals?.people ?? 0 })
                        }}</span>
                    </p>
                    <h2 :id="`t-${p.id}`" class="p-poll-title" dir="auto" :lang="theirs">
                        {{ p.title }}
                    </h2>
                </header>
                <img v-if="p.picture" class="p-poll-picture" :src="pictureUrl(p.picture)" alt="" />
                <p v-if="p.totals?.few" class="ui-muted">{{ w('few_closed') }}</p>
                <template v-else-if="listed(p)">
                    <p v-if="!p.items?.length" class="ui-muted">
                        {{ p.totals?.items ? r('texts_gone', { n: p.totals.items }) : r('texts_none') }}
                    </p>
                    <ul v-else class="p-entries">
                        <TextLine v-for="(i, n) in p.items" :key="n" :item="i" :label="label(p, i)" />
                    </ul>
                    <p v-if="p.more" class="ui-muted">{{ r('texts_more') }}</p>
                </template>
                <section v-for="(q, n) in questions(p)" v-else :key="q.id" class="p-shared-part">
                    <h3 v-if="q.title" class="ui-title-s" dir="auto" :lang="theirs">
                        {{ formatNumber(n + 1) }}. {{ q.title }}
                    </h3>
                    <img v-if="q.picture" class="p-poll-picture" :src="pictureUrl(q.picture)" alt="" />
                    <p
                        v-if="q.kind === 'text' || (p.kind === 'survey' && q.kind === 'words')"
                        class="ui-muted"
                    >
                        {{ w('people_answered', { n: q.totals.people }) }}. {{ r('words_kept') }}
                    </p>
                    <Results
                        v-else
                        :kind="q.kind"
                        :content="q.content"
                        :totals="q.totals"
                        :least="shared.min_shown"
                        :revealed="p.kind === 'quiz' || !!p.step?.revealed"
                        closed
                    />
                    <p v-if="q.content.other && q.totals.other" class="ui-caption ui-muted">
                        {{ r('words_kept') }}
                    </p>
                </section>
            </article>
            <footer class="p-shared-end">
                <p class="ui-muted">{{ r('until', { date: formatDate(shared.ends_at) }) }}</p>
                <Button v-if="shared.polls.length" class="ui-no-print" :icon="iconPrint" @click="print">{{
                    r('print')
                }}</Button>
            </footer>
        </template>
    </main>
</template>

<style>
.p-shared {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-32);
    max-inline-size: 44rem;
    padding-block-start: var(--kds-space-32);
}

.p-shared h1,
.p-shared h3 {
    overflow-wrap: anywhere;
}

.p-shared > .p-poll {
    padding-block-start: var(--kds-space-32);
    border-block-start: 1px solid var(--kds-color-divider);
}

.p-shared-part {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-12);
}

.p-shared-part + .p-shared-part {
    margin-block-start: var(--kds-space-16);
}

.p-shared-end {
    display: grid;
    justify-items: start;
    gap: var(--kds-space-16);
    padding-block-start: var(--kds-space-24);
    border-block-start: 1px solid var(--kds-color-divider);
}

@media print {
    .p-shared .p-poll > header,
    .p-shared-part,
    .p-shared .p-entry {
        break-inside: avoid;
    }
}
</style>
