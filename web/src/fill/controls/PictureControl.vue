<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, defineAsyncComponent, ref, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatBytes } from '@/lib/i18n/format';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconDelete, iconDraw, iconImage, iconPhotoCamera, iconStylus } from '@/ui/icons/icons';
import { useFill } from '../context';
import { picture, UnknownPicture } from '../pictures';
import { type FillKey, t } from '../wording';
import { useBlobUrl } from './blobUrl';
import { type ControlProps, groupAttrs } from './control';

const SketchDialog = defineAsyncComponent(() => import('./SketchDialog.vue'));
const PhotoDialog = defineAsyncComponent(() => import('./PhotoDialog.vue'));

// A photo, a photo with marks on it, a drawing or a signature.
const props = defineProps<ControlProps<'image'>>();
const fill = useFill();
const capture = computed(() => props.question.appearance.capture);
const draws = computed(() => capture.value === 'draw' || capture.value === 'signature');
const onlyNew = computed(() => capture.value === 'new' || capture.value === 'front');
/** Our own word: ODK forms have no way to say this. */
const keepPlace = computed(() =>
    props.question.appearance.others.some((o) => o.toLowerCase() === 'keep-location'),
);

const camera = useTemplateRef<HTMLInputElement>('camera');
const library = useTemplateRef<HTMLInputElement>('library');
const busy = ref(false);
const problem = ref<FillKey | null>(null);
const sketching = ref(false);
const taking = ref(false);
const under = ref<Blob | null>(null);
/** Whether this photo was cleaned here just now; what came with a draft was cleaned then. */
const cleaned = ref(false);
const url = useBlobUrl(() => props.question.value);

async function take(file: Blob | undefined) {
    if (!file) return;
    problem.value = null;
    busy.value = true;
    try {
        const photo = await picture(file, {
            maxPixels: props.question.settings.maxPixels,
            keepPlace: keepPlace.value,
        });
        if (photo.size > fill.maxFileBytes) problem.value = 'file_too_large';
        else {
            fill.give(props.question, photo);
            cleaned.value = !keepPlace.value;
            if (capture.value === 'annotate') await sketch();
        }
    } catch (e) {
        problem.value = e instanceof UnknownPicture ? 'photo_unknown' : 'photo_failed';
    } finally {
        busy.value = false;
    }
}

function picked(e: Event) {
    const input = e.target as HTMLInputElement;
    void take(input.files?.[0]);
    // The same photo chosen again must be noticed too.
    input.value = '';
}

/** On a computer the "camera" file input only opens a folder, so there we show the camera ourselves. */
function photograph() {
    const isPhone = matchMedia('(pointer: coarse)').matches;
    if (!isPhone && navigator.mediaDevices) taking.value = true;
    else camera.value?.click();
}

async function sketch() {
    under.value = draws.value ? null : ((await props.question.value?.blob()) ?? null);
    sketching.value = true;
}

const drawn = (blob: Blob) => fill.give(props.question, blob);

function remove() {
    fill.clear(props.question);
    cleaned.value = false;
}
</script>

<template>
    <div class="fill-files" v-bind="groupAttrs(attrs)">
        <figure v-if="question.value" class="fill-photo">
            <img v-if="url" :src="url" :alt="t(draws ? 'drawing_given' : 'photo_given')" />
            <figcaption class="ui-caption ui-muted">
                {{ formatBytes(question.value.size) }}
                <template v-if="cleaned"> · {{ t('photo_cleaned') }}</template>
            </figcaption>
        </figure>
        <Banner v-if="problem" tone="error">{{
            t(problem, { size: formatBytes(fill.maxFileBytes) })
        }}</Banner>
        <template v-if="draws">
            <Button
                :kind="question.value ? 'outlined' : 'tonal'"
                size="l"
                :icon="capture === 'draw' ? iconDraw : iconStylus"
                @click="sketch"
            >
                {{ t(`${capture === 'signature' ? 'sign' : 'draw'}${question.value ? '_again' : ''}`) }}
            </Button>
        </template>
        <template v-else>
            <input
                ref="camera"
                type="file"
                accept="image/*"
                hidden
                :capture="capture === 'front' ? 'user' : 'environment'"
                @change="picked"
            />
            <input ref="library" type="file" accept="image/*" hidden @change="picked" />
            <Button
                :kind="question.value ? 'outlined' : 'tonal'"
                size="l"
                :icon="iconPhotoCamera"
                :busy="busy"
                @click="photograph"
            >
                {{ t(question.value ? 'photo_again' : 'photo_take') }}
            </Button>
            <Button v-if="!onlyNew" size="l" :icon="iconImage" :disabled="busy" @click="library?.click()">
                {{ t(question.value ? 'photo_other' : 'photo_choose') }}
            </Button>
            <Button v-if="capture === 'annotate' && question.value" :icon="iconDraw" @click="sketch">
                {{ t('photo_mark') }}
            </Button>
        </template>
        <Button v-if="question.value" kind="danger-text" :icon="iconDelete" @click="remove">
            {{ draws ? common('remove') : t('photo_remove') }}
        </Button>
        <SketchDialog
            v-if="sketching && (draws || under)"
            v-model:open="sketching"
            :title="question.label?.plain || t('draw')"
            :kind="capture === 'annotate' ? 'annotate' : capture === 'signature' ? 'signature' : 'draw'"
            :under="under"
            @drawn="drawn"
        />
        <PhotoDialog v-if="taking" v-model:open="taking" :front="capture === 'front'" @photo="take" />
    </div>
</template>

<style>
.fill-files {
    display: grid;
    gap: var(--kds-space-8);
}

.fill-files > .ui-button-danger-text {
    justify-self: center;
}

/* Not a grid: in one, Firefox makes a sound as high as a film. */
.fill-photo {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
    padding: var(--kds-space-8);
    border-radius: var(--kds-radius-l);
    background: var(--kds-color-surface-container);
    text-align: center;
}

.fill-photo > img {
    max-block-size: 45vh;
    margin-inline: auto;
    border-radius: var(--kds-radius-m);
}
</style>
