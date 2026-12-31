<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconArrowBack } from '@/ui/icons/icons';
import Spinner from '@/ui/Spinner.vue';
import { useProject } from '../../project';
import { ITEMSETS } from '../forms/save';
import { type TrialFiles, trialFiles } from '../forms/trial';
import TryForm from '../forms/TryForm.vue';
import { useEditor } from './editor';
import { savedIn } from './model/entities';
import { infoOf } from './model/types';
import { useSession } from './session';
import { s } from './words';

// The form on screen as people will fill it in, without waiting for it to be saved. Fills its place on the page.
defineEmits<{ leave: [] }>();
const editor = useEditor();
const session = useSession();
const { can } = useProject();

/** The form as it is when the converter has seen the last change. It stays the same while somebody tries it. */
const source = shallowRef<({ xform: string } & TrialFiles) | null>(null);
const mistakes = computed(() => session.problems.some(({ problem }) => problem.severity === 'error'));
const EMPTY = /<(?:\w+:)?body\s*(?:\/>|>\s*<\/)/;
const empty = computed(() => !!source.value && EMPTY.test(source.value.xform));
/** Whether the last form without mistakes is the one before the first question. */
const beforeAny = () =>
    (mistakes.value || !!session.unchecked) &&
    EMPTY.test(session.xform!) &&
    editor.outline.all.some((item) => infoOf(item).asks);

watch(
    () => session.checking,
    (checking) => {
        if (checking || source.value || !session.xform || beforeAny()) return;
        const { xform, files, lists } = session;
        const { book } = editor;
        const parts = {
            files: [...files, { name: ITEMSETS }],
            fetchFile: (name: string) => session.contentOf(name),
            lists,
            columnsOf: (list: string) => [...new Set(savedIn(book, list).map((x) => x.column))],
        };
        source.value = { xform, ...trialFiles(parts, can('list.read')) };
    },
    { immediate: true },
);
</script>

<template>
    <div class="try-part">
        <div class="try-part-head">
            <Button kind="text" class="c-flush" :icon="iconArrowBack" @click="$emit('leave')">{{
                s('try_back')
            }}</Button>
            <p class="ui-muted">{{ s('try_note') }}</p>
        </div>
        <template v-if="source">
            <EmptyState v-if="empty" :heading="s('try_empty')" :text="s('try_empty_text')" />
            <template v-else>
                <Banner
                    v-if="session.unchecked"
                    tone="warning"
                    class="c-after-head"
                    :heading="s('unchecked')"
                >
                    {{ session.unchecked }}
                </Banner>
                <Banner v-else-if="mistakes" tone="warning" class="c-after-head" :heading="s('try_old')">
                    {{ s('try_old_text') }}
                </Banner>
                <TryForm :source="source" :which="source.xform" @leave="$emit('leave')" />
            </template>
        </template>
        <p v-else-if="session.checking" class="try-part-wait" role="status">
            <Spinner />{{ s('try_getting') }}
        </p>
        <Banner v-else-if="session.unchecked" tone="warning" :heading="s('unchecked')">
            {{ session.unchecked }}
            <template #actions>
                <Button kind="text" @click="session.check()">{{ common('try_again') }}</Button>
            </template>
        </Banner>
        <Banner v-else tone="warning" :heading="s('try_none')">{{ s('try_none_text') }}</Banner>
    </div>
</template>

<style>
.try-part-head {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-4);
    margin-block-end: var(--kds-space-16);
}

.try-part-wait {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
}
</style>
