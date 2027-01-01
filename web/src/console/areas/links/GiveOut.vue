<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { FormVersionDetail, PublicLinkOut } from '@/lib/api/types.gen';
import { NAMES } from '../people/draft';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import { iconAdd, iconClose, iconDownload, iconOpenInNew } from '@/ui/icons/icons';
import QrCode from '@/ui/QrCode.vue';
import IconButton from '@/ui/IconButton.vue';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import PageSection from '../../parts/PageSection.vue';
import { person } from '../../session';
import { questionAt, questionsIn, textIn } from '../forms/schema';
import { withAnswers } from './link';
import { saveCode } from './picture';
import { l } from './words';

// How people get the link: its address, a code to scan, and a piece of a website. Answers that are known already can
// go with the address, such as the district for the poster that hangs there.
const props = defineProps<{ link: PublicLinkOut; version: FormVersionDetail | null }>();
const page = person().site.certificate_page;

const known = ref<{ path: string; value: string }[]>([]);
const language = ref('');
const url = computed(() =>
    withAnswers(
        props.link.url,
        known.value.map((k) => [k.path, k.value]),
        language.value,
    ),
);
const schema = computed(() => props.version?.schema ?? null);
const quoted = (text: string) =>
    text.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
const frame = computed(
    () =>
        `<iframe src="${quoted(url.value)}" title="${quoted(schema.value?.title ?? props.link.name)}" style="width: 100%; height: 40rem; border: 0"></iframe>`,
);

const questions = computed(() =>
    questionsIn(schema.value)
        .filter((f) => f.control !== 'upload')
        .map((f) => ({ value: f.path, label: questionAt(f.path, schema.value) })),
);
const left = (own: string) =>
    questions.value.filter((q) => q.value === own || !known.value.some((k) => k.path === q.value));
/** The choices of a question, to pick from instead of typing what the spreadsheet calls them. */
const choicesOf = (path: string) =>
    (schema.value?.fields.find((f) => f.path === path)?.choices ?? []).map((c) => ({
        value: c.value,
        label: textIn(c.label, schema.value!) || c.value,
    }));
const add = () => known.value.push({ path: left('')[0]!.value, value: '' });
</script>

<template>
    <PageSection :heading="l('hand')" :text="l('hand_text')">
        <div class="l-hand">
            <QrCode :text="url" :label="l('code')" :size="168" />
            <div class="ui-stack l-hand-text">
                <CodeText :text="url" :label="l('address')" />
                <div class="ui-cluster">
                    <Button :icon="iconOpenInNew" :href="url" target="_blank" rel="noopener">{{
                        l('open')
                    }}</Button>
                    <Button :icon="iconDownload" @click="saveCode(url, link.name)">{{
                        l('code_save')
                    }}</Button>
                </div>
                <p v-if="page" class="ui-caption ui-muted">{{ l('certificate', { address: page }) }}</p>
            </div>
        </div>
    </PageSection>
    <PageSection v-if="questions.length" :heading="l('along')" :text="l('along_text')">
        <Select
            v-model="language"
            :label="l('language')"
            :options="[
                { value: '', label: l('language_any') },
                ...Object.entries(NAMES).map(([value, label]) => ({ value, label })),
            ]"
        />
        <div v-for="(k, i) in known" :key="i" class="c-row">
            <Select
                :label="l('prefill_question')"
                :options="left(k.path)"
                :model-value="k.path"
                @update:model-value="Object.assign(k, { path: $event, value: '' })"
            />
            <Select
                v-if="choicesOf(k.path).length"
                v-model="k.value"
                :label="l('answer')"
                :placeholder="l('answer_choose')"
                :options="choicesOf(k.path)"
            />
            <TextField v-else v-model="k.value" :label="l('answer')" autocomplete="off" />
            <IconButton
                :icon="iconClose"
                :label="l('prefill_drop', { question: questionAt(k.path, schema) })"
                @click="known.splice(i, 1)"
            />
        </div>
        <div v-if="left('').length">
            <Button :icon="iconAdd" @click="add">{{ l('along_add') }}</Button>
        </div>
        <Banner v-if="url !== link.url" tone="info">{{ l('along_changed') }}</Banner>
    </PageSection>
    <PageSection :heading="l('website')" :text="l('website_text')">
        <CodeText :text="frame" :label="l('website_code')" />
    </PageSection>
</template>

<style>
.l-hand {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: var(--kds-space-24);
}

.l-hand-text {
    flex: 1 1 14rem;
    min-inline-size: 0;
}
</style>
