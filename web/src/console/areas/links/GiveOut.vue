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
import { qrShape } from '@/ui/qr';
import PageSection from '../../parts/PageSection.vue';
import { person } from '../../session';
import { qrPicture } from '../../drawing';
import { fileName, saveAs } from '../../save';
import { questionAt, questionsOnce } from '../forms/schema';
import FirstAnswer from './FirstAnswer.vue';
import { withAnswers } from './link';
import { l } from './words';

// How people get the link: its address, a code to scan, and a piece of a website. Answers that are known already can
// go with the address, such as the district for the poster that hangs there.
const props = defineProps<{ link: PublicLinkOut; version: FormVersionDetail | null }>();
const page = person().site.certificate_page;

const known = ref<{ id: number; path: string; value: string }[]>([]);
const language = ref('');
const url = computed(() =>
    withAnswers(
        props.link.url,
        known.value.map((k) => [k.path, k.value]),
        language.value,
    ),
);
const fits = computed(() => qrShape(url.value) !== null);
const schema = computed(() => props.version?.schema ?? null);
const quoted = (text: string) =>
    text.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
/** Without `allow` the browser refuses a form in a frame the place, the camera and the microphone. */
const frame = computed(
    () =>
        `<iframe src="${quoted(url.value)}" title="${quoted(schema.value?.title ?? props.link.name)}" allow="geolocation; camera; microphone" style="width: 100%; height: 40rem; border: 0"></iframe>`,
);

/** Places, lines and orders have no way of writing that anybody knows by heart. */
const TYPES = ['string', 'int', 'integer', 'decimal', 'date', 'time', 'dateTime', 'select1', 'select'];
const simple = computed(() => questionsOnce(schema.value).filter((f) => TYPES.includes(f.type || 'string')));
/** Choices that are not in the form itself cannot be shown here, and a name that is none of them would be lost. */
const fields = computed(() => simple.value.filter((f) => !f.choices_from && !f.choices_cut));
const questions = computed(() =>
    fields.value.map((f) => ({ value: f.path, label: questionAt(f.path, schema.value) })),
);
const left = (own: string) =>
    questions.value.filter((q) => q.value === own || !known.value.some((k) => k.path === q.value));
const saveCode = async () => saveAs(await qrPicture(url.value), fileName(props.link.name, 'png'));
let rows = 0;
const add = () => known.value.push({ id: ++rows, path: left('')[0]!.value, value: '' });
</script>

<template>
    <PageSection :heading="l('hand')" :text="l('hand_text')">
        <div class="l-hand">
            <QrCode v-if="fits" :text="url" :label="l('code')" :size="168" />
            <div class="ui-stack l-hand-text">
                <CodeText class="l-long" :text="url" :label="l('address')" />
                <div class="ui-cluster">
                    <Button :icon="iconOpenInNew" :href="url" target="_blank" rel="noopener">{{
                        l('open')
                    }}</Button>
                    <Button v-if="fits" :icon="iconDownload" @click="saveCode">{{ l('code_save') }}</Button>
                </div>
                <p v-if="!fits">{{ l('code_long') }}</p>
                <p v-if="page" class="ui-caption ui-muted">{{ l('certificate', { address: page }) }}</p>
            </div>
        </div>
    </PageSection>
    <PageSection v-if="simple.length" :heading="l('along')" :text="l('along_text')">
        <Select
            v-model="language"
            :label="l('language')"
            :options="[
                { value: '', label: l('language_any') },
                ...Object.entries(NAMES).map(([value, label]) => ({ value, label })),
            ]"
        />
        <div v-for="(k, i) in known" :key="k.id" class="c-row">
            <Select
                :label="l('prefill_question')"
                :options="left(k.path)"
                :model-value="k.path"
                @update:model-value="Object.assign(k, { path: $event, value: '' })"
            />
            <FirstAnswer
                :key="k.path"
                v-model="k.value"
                :field="fields.find((f) => f.path === k.path)!"
                :schema="schema!"
            />
            <IconButton
                :icon="iconClose"
                :label="l('prefill_drop', { question: questionAt(k.path, schema) })"
                @click="known.splice(i, 1)"
            />
        </div>
        <div v-if="left('').length">
            <Button :icon="iconAdd" @click="add">{{ l('along_add') }}</Button>
        </div>
        <p v-if="fields.length < simple.length" class="ui-caption ui-muted">{{ l('along_left_out') }}</p>
        <Banner v-if="url !== link.url" tone="info">{{
            l(fits ? 'along_changed' : 'along_changed_address')
        }}</Banner>
    </PageSection>
    <PageSection :heading="l('website')" :text="l('website_text')">
        <CodeText class="l-long" :text="frame" :label="l('website_code')" />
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

/* One Bangla letter takes nine signs in an address. What is cut off here is copied all the same. */
.l-long code {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 8;
    overflow: hidden;
}
</style>
