<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { Question } from '@/engine/types';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconChevronRight, iconEdit, iconFlag, iconListAlt } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import { useFill } from '../context';
import { answerText, nameOf } from '../tree';
import { t } from '../wording';

// A record that came back with a request to change something: what was asked, and the answers it is about.
const props = defineProps<{
    note: string;
    by?: string | undefined;
    questions: readonly Question[];
    before: ReadonlyMap<string, string>;
}>();
const emit = defineEmits<{ go: [question: Question]; all: [] }>();
const fill = useFill();
const rows = computed(() =>
    props.questions.map((question) => ({
        question,
        now: answerText(question),
        changed: answerText(question) !== (props.before.get(question.id) ?? ''),
    })),
);
</script>

<template>
    <div class="fill-end">
        <h2 class="fill-label fill-overview-title" tabindex="-1" data-fill-focus>{{ t('request') }}</h2>
        <Banner tone="warning" :icon="iconFlag" :heading="by ? t('request_by', { name: by }) : undefined">
            <span class="fill-request-note">{{ note }}</span>
        </Banner>
        <ul v-if="rows.length" class="fill-cards">
            <li v-for="{ question, now, changed } in rows" :key="question.id" class="fill-entry-card">
                <button type="button" class="fill-card-open ui-press" @click="emit('go', question)">
                    <span class="fill-card-title" v-bind="fill.speech.value">{{ nameOf(question) }}</span>
                    <span class="ui-muted">{{ now || t('not_answered') }}</span>
                    <StatusChip v-if="changed" tone="success" :icon="iconEdit">{{ t('changed') }}</StatusChip>
                </button>
                <Icon :icon="iconChevronRight" size="s" />
            </li>
        </ul>
        <Button kind="text" :icon="iconListAlt" @click="emit('all')">{{ t('request_all') }}</Button>
    </div>
</template>

<style>
.fill-request-note {
    white-space: pre-line;
}
</style>
