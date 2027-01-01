<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts" generic="T extends { id: string }">
import { onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue';
import { onResize } from '@/ui/use/resize';
import type { Place } from '../state/lists';

// A list of many thousand lines that scrolls with the page. Only the lines near the screen are drawn, in blocks; empty
// room stands for the others. The slot draws one <li> and gives it what it gets as `place`, so that screen readers
// know how long the list is.
//
// Lines differ in height. That of a block is known once it has been drawn, and until then taken to be like the first
// ones. What is on the screen stays where it is when a block above it turns out higher or lower than that.
const props = defineProps<{
    items: readonly T[];
    /** Where to begin, instead of at the top. */
    start?: Place['at'] | undefined;
}>();
defineSlots<{ default(line: { item: T; place: Record<string, number> }): unknown }>();
defineExpose({ place: () => seen });

/** Lines in a block. */
const size = 20;
const list = useTemplateRef<HTMLElement>('list');
const drawn = shallowRef({ from: 0, to: 1, before: 0, after: 0 });
/** The heights of the blocks that have been drawn. */
let known: number[] = [];
/** The height of a line whose block has not been drawn. */
let line = 0;
/** The first line on the screen; null while the top of the list is in sight. */
let seen: Place['at'] = props.start ?? null;

const blocks = () => Math.ceil(props.items.length / size);
const heightOf = (block: number) =>
    known[block] ?? line * (Math.min((block + 1) * size, props.items.length) - block * size);

function heightBefore(block: number): number {
    let sum = 0;
    for (let b = 0; b < block; b++) sum += heightOf(b);
    return sum;
}

/** Draws the blocks that are on the screen when it begins at `top` in the list, and a screen's worth on either side. */
function draw(top: number): void {
    if (!line) {
        drawn.value = { from: 0, to: 1, before: 0, after: 0 };
        return;
    }
    const n = blocks();
    const begin = top - innerHeight;
    const end = top + 2 * innerHeight;
    let [from, before] = [0, 0];
    while (from < n - 1 && before + heightOf(from) < begin) before += heightOf(from++);
    let [to, until] = [from, before];
    while (to < n && until < end) until += heightOf(to++);
    let after = 0;
    for (let b = to; b < n; b++) after += heightOf(b);
    const now = drawn.value;
    if (now.from === from && now.to === to && now.before === before && now.after === after) return;
    drawn.value = { from, to, before, after };
}

/** Draws around the line that was the first on the screen, wherever it stands now. */
function drawAgain(): void {
    const at = seen ? props.items.findIndex((item) => item.id === seen!.id) : -1;
    if (at < 0) seen = null;
    const block = Math.floor(at / size);
    draw(seen ? heightBefore(block) + line * (at % size) - seen.top : topOf());
}

/** How far the top of the screen is below the top of the list. */
const topOf = () => -(list.value?.getBoundingClientRect().top ?? 0);

function firstSeen(): Place['at'] {
    const lines = topOf() > 0 ? [...list.value!.children] : [];
    const i = lines.findIndex((li) => li.getBoundingClientRect().bottom > 0);
    const item = props.items[drawn.value.from * size + i];
    return i >= 0 && item ? { id: item.id, top: lines[i]!.getBoundingClientRect().top } : null;
}

function look(): void {
    seen = firstSeen();
    draw(topOf());
}

/** After drawing: learns the heights, and puts the line that was the first on the screen back in its place. */
function settle(): void {
    const el = list.value;
    if (!el || props.items.length === 0) return;
    const { from, to, after } = drawn.value;
    const tops = [...el.children].map((li) => li.getBoundingClientRect().top);
    tops.push(el.getBoundingClientRect().bottom - after);
    for (let b = from; b < to; b++) {
        const i = (b - from) * size;
        known[b] = tops[Math.min(i + size, tops.length - 1)]! - tops[i]!;
    }
    if (!line) {
        line = (tops.at(-1)! - tops[0]!) / (tops.length - 1);
        return drawAgain();
    }
    const at = seen ? props.items.findIndex((item) => item.id === seen!.id) - from * size : -1;
    const moved = at >= 0 && at < tops.length - 1 ? tops[at]! - seen!.top : 0;
    if (Math.abs(moved) >= 1) scrollBy(0, moved);
    // After a jump to where nothing was drawn.
    seen ??= firstSeen();
}

watch(drawn, settle, { flush: 'post' });
watch(
    () => props.items,
    (now, before) => {
        // Blocks before the first line that differs are as high as they were.
        const same = now.findIndex((item, i) => item.id !== before[i]?.id);
        known = known.slice(0, Math.floor((same < 0 ? Math.min(now.length, before.length) : same) / size));
        drawAgain();
    },
);
watch(() => props.items, settle, { flush: 'post' });

let frame = 0;
function scrolled(): void {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(look);
}
let width = 0;
function resized(): void {
    const now = list.value?.clientWidth ?? 0;
    if (now === width) return settle();
    width = now;
    known = [];
    line = 0;
    settle();
}
let stop = () => {};
onMounted(() => {
    width = list.value!.clientWidth;
    settle();
    stop = onResize([list.value!], resized);
    addEventListener('scroll', scrolled, { passive: true });
});
onBeforeUnmount(() => {
    stop();
    cancelAnimationFrame(frame);
    removeEventListener('scroll', scrolled);
});
</script>

<template>
    <ul ref="list" class="ui-list a-long" :style="{ paddingBlock: `${drawn.before}px ${drawn.after}px` }">
        <template v-for="(item, i) in items.slice(drawn.from * size, drawn.to * size)" :key="item.id">
            <slot
                :item="item"
                :place="{ 'aria-setsize': items.length, 'aria-posinset': drawn.from * size + i + 1 }"
            />
        </template>
    </ul>
</template>

<style>
/* This list does itself what browsers do to keep what one reads in its place, and not all of them do it. */
.a-long {
    overflow-anchor: none;
}
</style>
