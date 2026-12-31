<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { LiveContent, LiveDraft } from '@/lib/api/types.gen';
import AnswerControl from '@/polls/answer/AnswerControl.vue';
import { type Asked, askedPart, pictureUrl, type Value } from '@/polls/room';
import { w } from '@/polls/words';
import { h } from './words';

// What participants will get on their phones, while the poll is being written. It can be tried out.
const props = defineProps<{ draft: LiveDraft }>();
/** An answer without words yet still has its line. */
const filled = (c: LiveContent): LiveContent =>
    c.options
        ? {
              ...c,
              options: c.options.map((o, i) => ({
                  ...o,
                  text: o.text || (o.picture ? '' : h('option_n', { n: i + 1 })),
              })),
          }
        : c;
const shown = computed<(Asked & { picture?: string | undefined })[]>(() => {
    const { kind, title, picture, content } = props.draft;
    if (kind === 'quiz' || kind === 'survey')
        return (content.parts ?? []).map((p) => ({
            ...askedPart(p),
            // In a quiz several can be chosen when several are right.
            content: filled(
                kind === 'quiz'
                    ? {
                          ...p,
                          max: (p.options?.filter((o) => o.correct).length ?? 0) > 1 ? p.options!.length : 1,
                      }
                    : p,
            ),
            picture: p.picture,
        }));
    return [
        {
            id: 'preview',
            kind: kind === 'ideas' || kind === 'questions' ? 'text' : kind,
            title,
            content: filled(content),
            picture,
        },
    ];
});
const tried = ref<Record<string, Value>>({});
watch(
    () => props.draft.kind,
    () => (tried.value = {}),
);
</script>

<template>
    <section class="h-preview" :aria-label="h('preview')">
        <h2 class="ui-label ui-muted">{{ h('preview') }}</h2>
        <div class="h-phone">
            <template v-if="draft.kind === 'quiz' || draft.kind === 'survey'">
                <p class="ui-title-s">{{ draft.title || h('question') }}</p>
                <p v-if="draft.content.intro" class="h-phone-intro">{{ draft.content.intro }}</p>
            </template>
            <div v-for="a in shown" :key="a.id" class="ui-stack-s">
                <img v-if="a.picture" class="h-picture-view" :src="pictureUrl(a.picture)" alt="" />
                <AnswerControl
                    :asked="a"
                    :label="a.title || h('question')"
                    :model-value="tried[a.id] ?? {}"
                    @update:model-value="tried = { ...tried, [a.id]: $event }"
                />
            </div>
            <p v-if="draft.kind === 'questions' && draft.content.moderated" class="ui-caption ui-muted">
                {{ w('ask_moderated') }}
            </p>
        </div>
    </section>
</template>

<style>
.h-preview {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
}

@media (min-width: 70.01em) {
    .h-preview {
        position: sticky;
        inset-block-start: var(--kds-space-24);
        max-block-size: calc(100vh - 2 * var(--kds-space-24));
        overflow-y: auto;
    }
}

.h-phone {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-24);
    max-inline-size: 24rem;
    padding: var(--kds-space-24) var(--kds-space-16);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: 1.5rem;
    background: var(--kds-color-surface);
}

.h-phone-intro {
    white-space: pre-line;
}
</style>
