<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { Field } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n';
import { iconAttachFile, iconEdit, iconWarning } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import { isEmpty, isPlace, say } from './answers';
import FileAnswer from './FileAnswer.vue';
import { useForm } from './form';
import { sizeOf } from './measure';
import { sortOf } from './shape';
import { useShown } from './shown';
import { d } from './words';

// One question and its answer, with what was answered at first when it has been corrected.
const props = defineProps<{ field: Field; at: string; value: unknown }>();
const { shape } = useForm();
const shown = useShown();

const sort = computed(() => sortOf(props.field));
const text = computed(() => say(shape, props.field, props.value));
const file = computed(() => shown.files.get(String(props.value)));
const first = computed(() => shown.first.get(props.at));
const flag = computed(() =>
    shown.flags.find((f) => f.path === props.field.path && (f.code === 'type' || f.code === 'choice')),
);
const note = computed(() => {
    const { value } = props;
    if (sort.value === 'line' && Array.isArray(value)) return sizeOf(value, props.field.type === 'geoshape');
    if (!isPlace(value)) return '';
    return [
        value.acc ? d('accuracy', { m: formatNumber(value.acc) }) : '',
        value.alt ? d('altitude', { m: formatNumber(value.alt) }) : '',
    ]
        .filter(Boolean)
        .join(' · ');
});
</script>

<template>
    <div class="d-answer">
        <p class="d-question">{{ shape.label(field.path) }}</p>
        <div class="d-value">
            <span v-if="isEmpty(value)" class="ui-muted">{{ d('not_answered') }}</span>
            <template v-else-if="sort === 'file'">
                <FileAnswer
                    v-if="file"
                    v-bind="file"
                    :record="shown.id"
                    :revision="shown.revision"
                    :field="field"
                />
                <StatusChip v-else tone="warning" :icon="iconAttachFile">{{
                    d(shown.missing.has(String(value)) ? 'file_not_here' : 'file_gone', {
                        name: String(value),
                    })
                }}</StatusChip>
            </template>
            <span v-else class="d-text">{{ text }}</span>
            <StatusChip v-if="first" tone="info" filled :icon="iconEdit">{{ d('corrected') }}</StatusChip>
            <p v-if="note" class="ui-caption ui-muted">{{ note }}</p>
            <p v-if="first" class="ui-caption ui-muted">
                {{
                    isEmpty(first.value)
                        ? d('first_empty')
                        : d('first_answer', { answer: say(shape, field, first.value) ?? '' })
                }}
            </p>
            <StatusChip v-if="flag" tone="warning" :icon="iconWarning">{{
                d(flag.code === 'type' ? 'flag_type' : 'flag_choice')
            }}</StatusChip>
        </div>
    </div>
</template>

<style>
.d-answer {
    display: grid;
    grid-template-columns: minmax(8rem, 2fr) minmax(0, 3fr);
    gap: var(--kds-space-4) var(--kds-space-24);
    padding-block: var(--kds-space-12);
    border-block-end: 1px solid var(--kds-color-divider);
}

.d-question {
    color: var(--kds-color-on-surface-variant);
    overflow-wrap: anywhere;
}

.d-value {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-4) var(--kds-space-8);
    min-inline-size: 0;
}

.d-value > p {
    flex-basis: 100%;
}

.d-text {
    font-weight: var(--kds-weight-strong);
    overflow-wrap: anywhere;
    white-space: pre-line;
}

@media (max-width: 37.49em) {
    .d-answer {
        grid-template-columns: minmax(0, 1fr);
    }
}

@media print {
    .d-answer {
        break-inside: avoid;
    }
}
</style>
