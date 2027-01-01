<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useTemplateRef } from 'vue';
import { t } from '@/fill/wording';
import { common } from '@/lib/i18n';
import { lazily } from '@/lib/lazily';
import Icon from '@/ui/Icon.vue';
import { iconVisibilityOff } from '@/ui/icons/icons';
import { focusable } from '@/ui/use/focus';
import ChoicesEditor from '../ChoicesEditor.vue';
import FormulaField from '../FormulaField.vue';
import type { Item } from '../model/outline';
import type { TypeInfo } from '../model/types';
import { typeText } from '../typeWords';
import { q } from '../words';
import AnswerInText from './AnswerInText.vue';
import { MEDIA } from './media';
import MediaFields from './MediaFields.vue';
import Notes from './Notes.vue';
import { useCells, useField, useFound } from './opened';
import { canShow } from './pretend';
import { needOf } from './need';
import WordingField from './WordingField.vue';

// One question as people will see it, or what the form does by itself where they see nothing.
const props = defineProps<{ item: Item; info: TypeInfo }>();
const cells = useCells(() => props.item);
const found = useFound(() => props.item);

/** Drawn by the screens for filling in a form, which bring their own wording. */
const AnswerPreview = lazily(async () => {
    const [preview] = await Promise.all([import('./AnswerPreview.vue'), t.load()]);
    return preview;
});

const isNote = computed(() => props.info.type === 'note');
const isChoice = computed(() => props.info.family === 'choice' && !canShow(props.info.type));
/** Without anything to read the form works it out and shows nothing. */
const unseen = computed(
    () => !!cells.text('calculation') && !['label', 'hint', ...MEDIA].some((column) => cells.text(column)),
);
const needed = computed(() => needOf(cells.text('required')) !== 'no');

const wording = useTemplateRef<{ insert(text: string): void }>('wording');
const formula = useTemplateRef<{ focus(): void }>('formula');
useField(
    // Where people see nothing, what is worked out is what one comes for.
    () => (props.info.type === 'calculate' ? ['calculation', 'label'] : []),
    () => formula.value?.focus(),
);
const choices = useTemplateRef<HTMLElement>('choices');
useField(
    () => (isChoice.value ? ['choice_filter'] : []),
    () => {
        // The rule for the choices is the last thing below them.
        const last = choices.value?.querySelector('.choices-editor > div:last-of-type');
        focusable(last ?? choices.value!)[0]?.focus();
    },
);
</script>

<template>
    <div v-if="info.asks" class="q-card">
        <div class="q-asked">
            <WordingField
                ref="wording"
                as="question"
                column="label"
                :item="item"
                :label="q(isNote ? 'wording_note' : 'wording')"
                :placeholder="q(isNote ? 'wording_write_note' : 'wording_write')"
            />
            <AnswerInText :item="item" @insert="wording?.insert($event)" />
            <span v-if="needed && info.answers" class="ui-caption ui-muted">{{ common('required') }}</span>
        </div>
        <MediaFields :item="item" />
        <WordingField
            as="hint"
            column="hint"
            :item="item"
            :label="q('set_hint')"
            :placeholder="q('hint_write')"
        />
        <p v-if="unseen" class="q-unseen">
            <Icon :icon="iconVisibilityOff" />{{ q('not_seen_without_wording') }}
        </p>
        <div v-if="isChoice" ref="choices">
            <ChoicesEditor :id="item.id" />
            <Notes :found="found.besides(['choice_filter'])" />
        </div>
        <AnswerPreview v-else-if="canShow(info.type) && !unseen" :item="item" />
        <p v-else-if="info.family === 'other'" class="ui-muted">{{ q('not_known', { type: item.type }) }}</p>
    </div>
    <div v-else class="q-card">
        <p class="q-unseen"><Icon :icon="iconVisibilityOff" />{{ q('not_seen') }}</p>
        <template v-if="info.type === 'calculate'">
            <h3 class="ui-label">{{ q('formula') }}</h3>
            <FormulaField :id="item.id" ref="formula" column="calculation" :label="q('formula')" />
            <Notes :found="found.besides(['calculation'])" />
        </template>
        <p v-else>{{ typeText(info.type) }}</p>
    </div>
</template>

<style>
.q-asked {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: start;
    gap: var(--kds-space-4);
}

.q-unseen {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    color: var(--kds-color-on-surface-variant);
}
</style>
