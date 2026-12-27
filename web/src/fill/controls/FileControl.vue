<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatBytes, toLocalDigits } from '@/lib/i18n/format';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconAudioFile, iconDelete, iconMic, iconUploadFile, iconVideocam } from '@/ui/icons/icons';
import { useFill } from '../context';
import { type FillKey, t } from '../wording';
import { useBlobUrl } from './blobUrl';
import { type ControlProps, groupAttrs } from './control';

// A recording, a film or any other file.
const props = defineProps<ControlProps<'audio' | 'video' | 'file'>>();
const fill = useFill();
const camera = useTemplateRef<HTMLInputElement>('camera');
const chooser = useTemplateRef<HTMLInputElement>('chooser');
const problem = ref<FillKey | null>(null);
const url = useBlobUrl(() => (props.question.type === 'file' ? null : props.question.value));

const accept = computed(
    () =>
        props.question.settings.accept ??
        { audio: 'audio/*', video: 'video/*', file: undefined }[props.question.type],
);
const canRecord = computed(
    () =>
        props.question.type === 'audio' &&
        props.question.settings.quality !== 'external' &&
        typeof MediaRecorder !== 'undefined' &&
        navigator.mediaDevices !== undefined,
);
/** "PDF". The name a file had is not kept, and the one it has in the record says nothing. */
const kind = computed(() => /\.(\w{2,5})$/.exec(props.question.value?.name ?? '')?.[1]?.toUpperCase());
const onlyNew = computed(() => props.question.appearance.capture === 'new');

/** Whether a file is one of `image/*,.pdf`. The list of the file window can be switched off by hand. */
function isWanted(file: File): boolean {
    const wanted = (accept.value ?? '')
        .split(',')
        .map((w) => w.trim().toLowerCase())
        .filter(Boolean);
    if (wanted.length === 0 || wanted.includes('*/*')) return true;
    const type = file.type.toLowerCase();
    return wanted.some((w) => {
        if (w.startsWith('.')) return file.name.toLowerCase().endsWith(w);
        return w.endsWith('/*') ? type.startsWith(w.slice(0, -1)) : type === w;
    });
}

function give(blob: Blob) {
    if (blob.size > fill.maxFileBytes) problem.value = 'file_too_large';
    else if (blob.size === 0) problem.value = 'file_empty';
    else {
        problem.value = null;
        fill.give(props.question, blob);
    }
}

function picked(e: Event) {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    if (isWanted(file)) give(file);
    else problem.value = 'file_wrong_kind';
}

// ---- Recording sound ----

const TYPES = ['audio/webm;codecs=opus', 'audio/mp4', 'audio/ogg;codecs=opus'];
/** Bits a second: enough to understand every word, and an hour stays small enough to send. */
const RATES: Record<string, number> = { 'voice-only': 24_000, low: 32_000, normal: 64_000 };

const recorder = ref<MediaRecorder | null>(null);
const starting = ref(false);
const seconds = ref(0);
let finished: Promise<void> = Promise.resolve();
const clock = computed(() => {
    const two = (n: number) => String(n).padStart(2, '0');
    return toLocalDigits(`${two(Math.floor(seconds.value / 60))}:${two(seconds.value % 60)}`);
});

async function record() {
    problem.value = null;
    starting.value = true;
    try {
        const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
        const mimeType = TYPES.find((type) => MediaRecorder.isTypeSupported(type));
        const made = new MediaRecorder(stream, {
            ...(mimeType ? { mimeType } : {}),
            audioBitsPerSecond: RATES[props.question.settings.quality ?? 'normal'] ?? 64_000,
        });
        follow(made, stream);
        made.start(1000);
        recorder.value = made;
    } catch (e) {
        const refused = e instanceof DOMException && e.name === 'NotAllowedError';
        problem.value = refused ? 'microphone_denied' : 'microphone_none';
    } finally {
        starting.value = false;
    }
}

function follow(made: MediaRecorder, stream: MediaStream) {
    const parts: Blob[] = [];
    let size = 0;
    seconds.value = 0;
    const timer = setInterval(() => seconds.value++, 1000);
    made.addEventListener('dataavailable', ({ data }) => {
        parts.push(data);
        size += data.size;
        if (size > fill.maxFileBytes * 0.98) stop();
    });
    finished = new Promise((resolve) => {
        made.addEventListener('stop', () => {
            clearInterval(timer);
            stream.getTracks().forEach((track) => track.stop());
            recorder.value = null;
            give(new Blob(parts, { type: made.mimeType.split(';')[0] ?? 'audio/webm' }));
            resolve();
        });
    });
}

function stop() {
    if (recorder.value?.state !== 'inactive') recorder.value?.stop();
}

/** Going to another question ends the recording and keeps it. */
const unregister = fill.beforeLeaving(async () => {
    stop();
    await finished;
});
onBeforeUnmount(() => {
    unregister();
    stop();
});
</script>

<template>
    <div class="fill-files" v-bind="groupAttrs(attrs)">
        <div v-if="question.value && !recorder" class="fill-photo">
            <audio
                v-if="question.type === 'audio' && url"
                controls
                :src="url"
                :aria-label="t('recording_given')"
            />
            <video
                v-else-if="question.type === 'video' && url"
                controls
                playsinline
                :src="url"
                :aria-label="t('film_given')"
            />
            <p v-else class="fill-file-name">{{ kind ? t('file_given', { kind }) : t('a_file') }}</p>
            <p class="ui-caption ui-muted">{{ formatBytes(question.value.size) }}</p>
        </div>
        <div v-if="recorder" class="fill-card fill-recording">
            <p role="status"><span class="fill-recording-dot" />{{ t('recording') }}</p>
            <p class="ui-title ui-num" role="timer">{{ clock }}</p>
            <Button kind="filled" size="l" @click="stop">{{ t('recording_stop') }}</Button>
        </div>
        <Banner v-if="problem" tone="error">{{
            t(problem, { size: formatBytes(fill.maxFileBytes) })
        }}</Banner>
        <template v-if="!recorder">
            <input
                v-if="question.type === 'video'"
                ref="camera"
                type="file"
                accept="video/*"
                capture="environment"
                hidden
                @change="picked"
            />
            <input ref="chooser" type="file" hidden :accept="accept" @change="picked" />
            <Button
                v-if="canRecord"
                :kind="question.value ? 'outlined' : 'tonal'"
                size="l"
                :icon="iconMic"
                :busy="starting"
                @click="record"
            >
                {{ t(question.value ? 'record_again' : 'record') }}
            </Button>
            <Button
                v-if="question.type === 'video'"
                :kind="question.value ? 'outlined' : 'tonal'"
                size="l"
                :icon="iconVideocam"
                @click="camera?.click()"
            >
                {{ t(question.value ? 'film_again' : 'film') }}
            </Button>
            <Button
                v-if="!onlyNew || (question.type === 'audio' && !canRecord)"
                :kind="question.type === 'file' && !question.value ? 'tonal' : 'outlined'"
                size="l"
                :icon="question.type === 'audio' ? iconAudioFile : iconUploadFile"
                @click="chooser?.click()"
            >
                {{ t(question.value ? 'file_other' : 'file_choose') }}
            </Button>
            <p class="ui-field-note">{{ t('file_limit', { size: formatBytes(fill.maxFileBytes) }) }}</p>
            <Button v-if="question.value" kind="danger-text" :icon="iconDelete" @click="fill.clear(question)">
                {{ common('remove') }}
            </Button>
        </template>
    </div>
</template>

<style>
.fill-photo > :is(audio, video) {
    inline-size: 100%;
    max-block-size: 45vh;
}

.fill-file-name {
    overflow-wrap: anywhere;
}

.fill-recording {
    justify-items: center;
    text-align: center;
}

.fill-recording-dot {
    display: inline-block;
    inline-size: 0.75rem;
    block-size: 0.75rem;
    margin-inline-end: var(--kds-space-8);
    border-radius: 50%;
    background: var(--kds-color-error);
    animation: ui-breathe 1.5s infinite;
}

@media (prefers-reduced-motion: reduce) {
    .fill-recording-dot {
        animation: none;
    }
}
</style>
