<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, useTemplateRef, watch } from 'vue';
import { common } from '@/lib/i18n/common';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconDelete, iconUndo } from '@/ui/icons/icons';
import TextField from '@/ui/TextField.vue';
import { blobOf } from '../pictures';
import { t } from '../wording';

// A sheet to draw on: a signature, a sketch, or marks on a photo. People who cannot draw with a finger or a
// mouse can sign by typing their name.
const props = defineProps<{
    title: string;
    kind: 'annotate' | 'draw' | 'signature';
    under?: Blob | null | undefined;
}>();
const open = defineModel<boolean>('open', { required: true });
const emit = defineEmits<{ drawn: [picture: Blob] }>();

type Point = readonly [x: number, y: number];
interface Stroke {
    readonly colour: string;
    readonly width: number;
    readonly points: Point[];
}

// The ink of a drawing goes into the record, so it does not follow the colours of the screen.
const COLOURS = [
    ['black', '#111111'],
    ['red', '#d11a1a'],
    ['blue', '#1450d2'],
    ['yellow', '#ffd21f'],
] as const;
const LONGEST = 1600;

const canvas = useTemplateRef<HTMLCanvasElement>('canvas');
const strokes = shallowRef<readonly Stroke[]>([]);
const colour = ref<string>(COLOURS[props.kind === 'annotate' ? 1 : 0][1]);
const typed = ref('');
const photo = shallowRef<ImageBitmap | null>(null);
const size = computed(() => {
    if (photo.value) {
        const { width, height } = photo.value;
        const share = Math.min(1, LONGEST / Math.max(width, height));
        return { width: Math.round(width * share), height: Math.round(height * share) };
    }
    return props.kind === 'signature' ? { width: 1200, height: 480 } : { width: 1200, height: 900 };
});
const empty = computed(() => strokes.value.length === 0 && typed.value.trim() === '');

function line(pen: CanvasRenderingContext2D, { points, colour, width }: Stroke, from = 0) {
    pen.strokeStyle = colour;
    pen.lineWidth = width;
    pen.lineCap = 'round';
    pen.lineJoin = 'round';
    pen.beginPath();
    const [first] = points.slice(from);
    if (!first) return;
    pen.moveTo(...first);
    // A dot is a line to where it began.
    for (const p of points.slice(from)) pen.lineTo(...p);
    pen.stroke();
}

function draw() {
    const el = canvas.value;
    const pen = el?.getContext('2d');
    if (!el || !pen) return;
    pen.fillStyle = 'white';
    pen.fillRect(0, 0, el.width, el.height);
    if (photo.value) pen.drawImage(photo.value, 0, 0, el.width, el.height);
    const name = typed.value.trim();
    if (name) {
        pen.fillStyle = COLOURS[0][1];
        pen.textAlign = 'center';
        pen.textBaseline = 'middle';
        pen.font = `italic 120px ${getComputedStyle(document.body).fontFamily}`;
        const shrink = Math.min(1, (el.width - 80) / pen.measureText(name).width);
        pen.font = `italic ${Math.floor(120 * shrink)}px ${getComputedStyle(document.body).fontFamily}`;
        pen.fillText(name, el.width / 2, el.height / 2);
    }
    for (const stroke of strokes.value) line(pen, stroke);
}
watch([canvas, strokes, typed, size], draw, { flush: 'post' });
watch(
    () => props.under,
    async (under) => {
        photo.value = under ? await createImageBitmap(under).catch(() => null) : null;
    },
    { immediate: true },
);
onBeforeUnmount(() => photo.value?.close());

let now: Stroke | null = null;

function spot(e: PointerEvent): Point {
    const el = canvas.value!;
    const box = el.getBoundingClientRect();
    return [
        ((e.clientX - box.left) * el.width) / box.width,
        ((e.clientY - box.top) * el.height) / box.height,
    ];
}

function down(e: PointerEvent) {
    if (e.button !== 0 || now) return;
    canvas.value?.setPointerCapture?.(e.pointerId);
    const width = Math.max(size.value.width, size.value.height) / (props.kind === 'signature' ? 200 : 160);
    now = { colour: colour.value, width, points: [spot(e)] };
    move(e);
}

function move(e: PointerEvent) {
    const pen = canvas.value?.getContext('2d');
    if (!now || !pen) return;
    const from = now.points.length - 1;
    const between = e.getCoalescedEvents?.() ?? [];
    now.points.push(...(between.length > 0 ? between : [e]).map(spot));
    line(pen, now, from);
}

function up() {
    if (now) strokes.value = [...strokes.value, now];
    now = null;
}

function clear() {
    strokes.value = [];
    typed.value = '';
}

async function done() {
    draw();
    const type = props.kind === 'annotate' ? 'image/jpeg' : 'image/png';
    emit('drawn', await blobOf(canvas.value!, type));
    open.value = false;
}
</script>

<template>
    <Dialog v-model:open="open" size="l" class="fill-sketch" :title="title">
        <div class="ui-stack-s">
            <canvas
                ref="canvas"
                class="fill-sketch-sheet"
                role="img"
                :aria-label="t(kind === 'signature' ? 'sign_here' : 'draw_here')"
                :width="size.width"
                :height="size.height"
                @pointerdown="down"
                @pointermove="move"
                @pointerup="up"
                @pointercancel="up"
            />
            <div class="fill-sketch-tools">
                <div v-if="kind !== 'signature'" class="ui-cluster" role="radiogroup" :aria-label="t('ink')">
                    <label v-for="[name, value] in COLOURS" :key="name" class="fill-ink">
                        <input
                            v-model="colour"
                            type="radio"
                            name="fill-ink"
                            class="ui-check-input"
                            :value="value"
                            :aria-label="t(`ink_${name}`)"
                        />
                        <span class="fill-ink-dot" :style="{ background: value }" />
                    </label>
                </div>
                <IconButton
                    :icon="iconUndo"
                    :label="t('stroke_undo')"
                    :disabled="!strokes.length"
                    @click="strokes = strokes.slice(0, -1)"
                />
                <IconButton :icon="iconDelete" :label="t('sheet_clear')" :disabled="empty" @click="clear" />
            </div>
            <TextField
                v-if="kind === 'signature'"
                v-model="typed"
                autocomplete="off"
                :label="t('sign_typed')"
            />
        </div>
        <template #actions="{ close }">
            <Button kind="text" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" :disabled="empty" @click="done">{{ common('done') }}</Button>
        </template>
    </Dialog>
</template>

<style>
.fill-sketch-sheet {
    display: block;
    inline-size: auto;
    max-inline-size: 100%;
    block-size: auto;
    max-block-size: 60vh;
    margin-inline: auto;
    border: var(--kds-size-border) solid var(--kds-color-outline);
    border-radius: var(--kds-radius-s);
    cursor: crosshair;
    touch-action: none;
}

.fill-sketch-tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
}

.fill-ink {
    position: relative;
    display: grid;
    place-items: center;
    inline-size: 3rem;
    block-size: 3rem;
}

.fill-ink-dot {
    inline-size: 1.75rem;
    block-size: 1.75rem;
    border: 2px solid var(--kds-color-outline);
    border-radius: 50%;
}

.fill-ink > :checked + .fill-ink-dot {
    outline: 3px solid var(--kds-color-primary);
    outline-offset: 2px;
}

.fill-ink > :focus-visible + .fill-ink-dot {
    outline: 3px solid var(--kds-color-focus-ring);
    outline-offset: 4px;
}
</style>
