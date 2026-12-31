<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import type { LiveContent, LiveDraft } from '@/lib/api/types.gen';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import PageHeader from '@/ui/PageHeader.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import { kindName } from '@/polls/kinds';
import { KINDS } from '@/polls/room';
import NotFound from '../../frame/NotFound.vue';
import { snapshot, useSubmit, useUnsaved } from '../../form';
import SaveChanges from '../../parts/SaveChanges.vue';
import { useTitle } from '../../title';
import ContentFields from './ContentFields.vue';
import { draftOf, newDraft, problems, withoutBlanks, withStepsOf } from './draft';
import PartsField from './PartsField.vue';
import { picturesSent, sending } from './picture';
import PictureField from './PictureField.vue';
import PollPreview from './PollPreview.vue';
import { useSession } from './session';
import { h } from './words';

// Writes a new poll, or changes one. Beside it stands what people will get on their phones.
const session = useSession();
const route = useRoute();
const router = useRouter();
const id = (route.params['poll'] as string | undefined) ?? '';
const before = id ? session.room.interactions.find((i) => i.id === id) : undefined;
const kind = before?.kind ?? (route.params['kind'] as string);
const known = (KINDS as readonly string[]).includes(kind) && (!id || !!before);

const draft = ref<LiveDraft>(before ? draftOf(before) : newDraft(known ? kind : 'choice'));
/** How the poll was when this page was opened. The server compares it, so nobody overwrites somebody else. */
const revision = ref(before?.revision ?? '');
const saved = ref(snapshot(draft.value));
const dirty = computed(() => snapshot(draft.value) !== saved.value);
let done = false;
useUnsaved(() => !done && dirty.value);
useTitle(() => (id ? (before?.title ?? h('edit')) : kindName(kind)));

const now = computed(() => session.room.interactions.find((i) => i.id === id));
const answered = computed(() => (now.value?.totals?.people ?? 0) > 0);
/** What is changed with a button while the poll runs is not on this page from its start on. */
const begun = computed(() => (now.value?.state ?? 'draft') !== 'draft');
/** Options and questions that must stay while there are answers to them. */
const fixed = computed(() => {
    if (!answered.value || !before) return undefined;
    const { options = [], parts = [] } = before.content;
    return new Set([...options, ...parts, ...parts.flatMap((p) => p.options ?? [])].map((x) => x.id));
});
/** Somebody else has saved the poll since. */
const meanwhile = computed(() => !!now.value?.revision && now.value.revision !== revision.value);

const put = (change: Partial<LiveContent>) =>
    (draft.value = { ...draft.value, content: { ...draft.value.content, ...change } });
function takeTheirs() {
    draft.value = draftOf(now.value!);
    saved.value = snapshot(draft.value);
    revision.value = now.value!.revision ?? '';
    form.clear();
}

/** What the server says about a field that has a place on this page stands beside it. */
const shown = (field: string) =>
    /^(title|content\.(intro|options|parts|(groups|labels)\.\d+\.name|(parts\.\d+\.)?(title|min|max|options(\.\d+\.text)?)))$/.test(
        field,
    );
const form = useSubmit(
    shown,
    async (attempt) => {
        const path = { session: session.id };
        const body = before && now.value ? withStepsOf(draft.value, before, now.value) : draft.value;
        if (id)
            await call('PUT /api/v1/live/{session}/interactions/{interaction}', {
                path: { ...path, interaction: id },
                body: { draft: body, revision: revision.value },
            });
        else await call('POST /api/v1/live/{session}/interactions', { path, body, attempt });
        done = true;
        session.look();
        await router.replace(id ? session.at('polls', id) : session.at());
        showSnack(h(id ? 'poll_saved' : 'poll_added'));
    },
    () => {
        draft.value = withoutBlanks(draft.value, fixed.value);
        return problems(draft.value);
    },
);
/** A picture that is still on its way belongs to the poll as well. */
async function save(e: Event) {
    // Vue forgets currentTarget once this function waits.
    const from = { currentTarget: e.currentTarget } as Event;
    if (await picturesSent()) await form.submit(from);
}
const boards = () =>
    (['each', 'end', 'off'] as const).map((b) => ({
        value: b,
        label: h(`board_${b}`),
        hint: h(`board_${b}_hint`),
    }));
</script>

<template>
    <NotFound v-if="!known" />
    <template v-else>
        <PageHeader
            :title="id ? h('edit_kind', { kind: kindName(kind) }) : kindName(kind)"
            :note="h(`about_${kind as 'choice'}`)"
            :above="[...session.above(), ...(id ? [] : [{ label: h('add'), to: session.at('add') }])]"
        />
        <Banner v-if="meanwhile && !done" class="c-after-head" tone="warning" :heading="h('meanwhile')">
            {{ h('meanwhile_text') }}
            <template #actions
                ><Button kind="text" @click="takeTheirs">{{ h('meanwhile_take') }}</Button></template
            >
        </Banner>
        <Banner v-else-if="answered" class="c-after-head" :heading="h('has_answers')">{{
            h('has_answers_text')
        }}</Banner>
        <div class="h-write">
            <form class="ui-stack-l" novalidate :inert="form.busy" @submit.prevent="save">
                <TextField
                    v-model="draft.title"
                    autocomplete="off"
                    :label="['quiz', 'survey', 'questions'].includes(kind) ? h('title') : h('question')"
                    :hint="kind === 'questions' ? h('questions_title_hint') : undefined"
                    :error="form.errors['title']"
                />
                <template v-if="kind === 'quiz' || kind === 'survey'">
                    <TextArea
                        v-if="kind === 'survey'"
                        optional
                        :rows="2"
                        :limit="1000"
                        :label="h('intro')"
                        :hint="h('intro_hint')"
                        :error="form.errors['content.intro']"
                        :model-value="draft.content.intro ?? ''"
                        @update:model-value="put({ intro: $event })"
                    />
                    <section class="ui-stack-s" :aria-label="h('questions')">
                        <h2 class="ui-title-s">{{ h('questions') }}</h2>
                        <PartsField
                            :of="kind"
                            :errors="form.errors"
                            :fixed="fixed"
                            :model-value="draft.content.parts ?? []"
                            @update:model-value="put({ parts: $event })"
                        />
                    </section>
                    <template v-if="kind === 'quiz'">
                        <Checkbox
                            :label="h('speed')"
                            :hint="h('speed_hint')"
                            :model-value="!!draft.content.speed"
                            @update:model-value="put({ speed: $event })"
                        />
                        <RadioGroup
                            :label="h('board')"
                            :options="boards()"
                            :model-value="(draft.content.board ?? 'each') as 'each'"
                            @update:model-value="put({ board: $event ?? 'each' })"
                        />
                    </template>
                </template>
                <ContentFields
                    v-else
                    v-model="draft.content"
                    at="content."
                    :kind="kind"
                    :errors="form.errors"
                    :fixed="fixed"
                    :answered="answered"
                    :names="session.session.names !== 'off'"
                    :begun="begun"
                />
                <Checkbox
                    v-if="kind !== 'quiz' && kind !== 'questions'"
                    :label="h('stays')"
                    :hint="h('stays_hint')"
                    :model-value="!!draft.content.stays"
                    @update:model-value="put({ stays: $event })"
                />
                <Checkbox
                    v-if="kind !== 'quiz' && kind !== 'questions' && !begun"
                    :label="h('results_shown')"
                    :hint="h('results_shown_hint')"
                    :model-value="draft.results === 'shown'"
                    @update:model-value="draft.results = $event ? 'shown' : 'hidden'"
                />
                <PictureField v-model="draft.picture" />
                <Checkbox
                    v-if="draft.picture && kind !== 'quiz' && kind !== 'questions'"
                    :label="h('picture_first')"
                    :hint="h('picture_first_hint')"
                    :model-value="!!draft.content.picture_first"
                    @update:model-value="put({ picture_first: $event })"
                />
                <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <SaveChanges
                        :fresh="!id"
                        :dirty="dirty"
                        :label="id ? undefined : h('add_this')"
                        :busy="form.busy || sending > 0"
                    />
                </div>
            </form>
            <PollPreview :draft="withoutBlanks(draft, fixed)" />
        </div>
    </template>
</template>

<style>
.h-write {
    display: grid;
    grid-template-columns: minmax(0, 40rem) minmax(0, 24rem);
    align-items: start;
    gap: var(--kds-space-32) var(--kds-space-64);
}

@media (max-width: 70em) {
    .h-write {
        grid-template-columns: minmax(0, 40rem);
    }
}
</style>
