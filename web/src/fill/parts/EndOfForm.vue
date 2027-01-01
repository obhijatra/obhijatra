<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import type { Question } from '@/engine/types';
import { formatList, formatNumber } from '@/lib/i18n/format';
import Banner from '@/ui/Banner.vue';
import Icon from '@/ui/Icon.vue';
import { iconChevronRight, iconError } from '@/ui/icons/icons';
import Button from '@/ui/Button.vue';
import { common } from '@/lib/i18n/common';
import { useFill } from '../context';
import { childrenOf, entryTitle, failedRules, nameOf } from '../tree';
import { type FillKey, t } from '../wording';
import { FaultLine } from './FaultLine';

// After the last question: how much was answered, what is still wrong, and what the two buttons do.
const props = defineProps<{ words: { finalise: FillKey; about: FillKey; draft: FillKey | null } }>();
const emit = defineEmits<{ go: [question: Question] }>();
const fill = useFill();

const problems = computed(() => fill.problems());
const counts = computed(() => {
    const { answered, notRelevant, leftBlank } = fill.session.summary;
    // Text that cannot be read counts as a problem, not as left blank.
    const unread = problems.value.filter(
        (p) => fill.unread.has(p.question.id) && !p.question.required,
    ).length;
    return {
        answered,
        skipped: notRelevant + leftBlank - unread,
        notRelevant,
        leftBlank: leftBlank - unread,
    };
});
const failed = computed(() => failedRules(fill.session).map((rule) => rule.name));
const drawn = ref(30);

/** "Rahima · Age", for a question that is asked about each entry. */
function placeOf(question: Question): string {
    const entries: string[] = [];
    for (let at = question.parent; at; at = at.parent)
        if (at.kind === 'instance') entries.unshift(entryTitle(at));
    return entries.join(' · ');
}

/** The form may have nothing to ask at all. */
const isEmpty = computed(() =>
    fill.session.nodes.every((n) => childrenOf(n).length === 0 && n.kind !== 'question'),
);

const heading = useTemplateRef<HTMLElement>('heading');
defineExpose({ focusProblems: () => heading.value?.focus() });
</script>

<template>
    <div class="fill-end">
        <h2 class="fill-label fill-overview-title" tabindex="-1" data-fill-focus>{{ t('end') }}</h2>
        <p v-if="!isEmpty" class="ui-muted">{{ t('end_check') }}</p>
        <dl class="fill-counts">
            <div>
                <dt>{{ t('count_answered') }}</dt>
                <dd class="ui-num">{{ formatNumber(counts.answered) }}</dd>
            </div>
            <div>
                <dt>{{ t('count_skipped') }}</dt>
                <dd class="ui-num">{{ formatNumber(counts.skipped) }}</dd>
            </div>
            <div :class="{ 'fill-count-bad': problems.length }">
                <dt>{{ t('count_problems') }}</dt>
                <dd class="ui-num">{{ formatNumber(problems.length) }}</dd>
            </div>
        </dl>
        <section v-if="problems.length" class="fill-problems" :aria-label="t('problems_list')">
            <h3 ref="heading" class="ui-title-s" tabindex="-1">
                {{ common('fix_problems', { n: problems.length }) }}
            </h3>
            <ul class="fill-problem-list">
                <li v-for="{ question, fault } in problems.slice(0, drawn)" :key="question.id">
                    <button type="button" class="fill-problem ui-press" @click="emit('go', question)">
                        <Icon :icon="iconError" size="s" class="fill-problem-icon" />
                        <span>
                            <span v-if="placeOf(question)" class="ui-caption ui-muted">{{
                                placeOf(question)
                            }}</span>
                            <strong v-bind="fill.speech.value">{{ nameOf(question) }}</strong>
                            <FaultLine :fault="fault" />
                        </span>
                        <Icon :icon="iconChevronRight" size="s" />
                    </button>
                </li>
            </ul>
            <Button v-if="drawn < problems.length" kind="text" @click="drawn += 100">{{
                common('show_more')
            }}</Button>
        </section>
        <Banner v-else-if="!failed.length" tone="success" :heading="t('no_problems')">{{
            t('no_problems_text')
        }}</Banner>
        <Banner v-if="failed.length" tone="warning" :heading="t('rules_failed')">{{
            t('rules_failed_text', { names: formatList(failed) })
        }}</Banner>
        <p v-if="counts.skipped" class="ui-muted">
            {{
                counts.leftBlank === 0
                    ? t('skipped_all')
                    : counts.notRelevant === 0
                      ? t('blank_all', { n: counts.leftBlank })
                      : t('skipped_some', { n: counts.leftBlank })
            }}
        </p>
        <dl class="fill-choices-explained">
            <div v-if="props.words.draft">
                <dt>{{ t('save_draft') }}</dt>
                <dd class="ui-muted">{{ t(props.words.draft) }}</dd>
            </div>
            <div>
                <dt>{{ t(props.words.finalise) }}</dt>
                <dd class="ui-muted">{{ t(props.words.about) }}</dd>
            </div>
        </dl>
    </div>
</template>

<style>
.fill-end {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-16);
}

.fill-counts {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(5.5rem, 1fr));
    gap: var(--kds-space-8);
}

.fill-counts > div {
    display: flex;
    flex-direction: column-reverse;
    justify-content: flex-end;
    padding: var(--kds-space-12);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-m);
    text-align: center;
}

.fill-counts dt {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.fill-counts dd {
    font-size: var(--kds-type-headline-s-size);
    font-weight: var(--kds-weight-strong);
}

.fill-count-bad {
    border-color: var(--kds-color-error);
}

.fill-count-bad dd {
    color: var(--kds-color-error);
}

.fill-problems {
    padding: var(--kds-space-16) var(--kds-space-8) var(--kds-space-8);
    border: 2px solid var(--kds-color-error);
    border-radius: var(--kds-radius-l);
}

.fill-problems > h3 {
    padding-inline: var(--kds-space-8);
}

.fill-problem {
    display: grid;
    grid-template-columns: auto 1fr auto;
    align-items: center;
    gap: var(--kds-space-12);
    inline-size: 100%;
    padding: var(--kds-space-12) var(--kds-space-8);
    border-radius: var(--kds-radius-m);
}

.fill-problem > span {
    display: grid;
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.fill-problem-icon {
    color: var(--kds-color-error);
}

.fill-choices-explained {
    display: grid;
    gap: var(--kds-space-12);
}

.fill-choices-explained dt {
    font-weight: var(--kds-weight-strong);
}
</style>
