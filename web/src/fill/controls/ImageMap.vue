<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef, watch } from 'vue';
import type { Question } from '@/engine/types';
import { useFill } from '../context';
import { t } from '../wording';

// A drawing whose parts are the choices: a body, a map of a camp. The list below it says the same in words and
// is what the keyboard and screen readers use.
const props = defineProps<{ question: Question; chosen: ReadonlySet<string>; many: boolean }>();
const emit = defineEmits<{ choose: [value: string, on: boolean] }>();
const fill = useFill();
const host = useTemplateRef<HTMLElement>('host');
const failed = ref(false);
let parts = new Map<string, Element>();

const labels = computed(() => new Map(props.question.choices.map((c) => [c.value, c.label.plain])));
/** The part under the finger or already chosen, in words. */
const said = computed(() => [...props.chosen].map((v) => labels.value.get(v) ?? v).join(', '));

const LOOK = `
:host { display: block; }
svg { display: block; max-inline-size: 100%; block-size: auto; max-block-size: 60vh; margin-inline: auto; }
[data-choice] { cursor: pointer; }
[data-choice]:hover { opacity: 0.8; }
[data-chosen], [data-chosen] * { fill: var(--fill-chosen-part) !important; fill-opacity: 0.75 !important; }
[data-chosen] { stroke: var(--kds-color-qr-dark) !important; stroke-width: 2px !important; vector-effect: non-scaling-stroke; }
`;

/** Leaves only drawing: no scripts, no pages inside pages, nothing fetched from elsewhere. */
function clean(svg: Element): void {
    for (const el of svg.querySelectorAll('script, foreignObject, iframe, animate, set, style')) el.remove();
    for (const el of [svg, ...svg.querySelectorAll('*')]) {
        for (const name of el.getAttributeNames()) {
            const value = el.getAttribute(name) ?? '';
            const isLink = /(?:^|:)href$/i.test(name) && !/^(?:#|data:image\/(?:png|jpeg|webp))/i.test(value);
            if (/^on/i.test(name) || isLink || /url\((?!\s*['"]?#)/i.test(value)) el.removeAttribute(name);
        }
    }
}

function mark() {
    for (const [value, el] of parts) el.toggleAttribute('data-chosen', props.chosen.has(value));
}

async function draw(name: string | null) {
    const root = host.value?.shadowRoot ?? host.value?.attachShadow({ mode: 'open' });
    if (!root) return;
    root.replaceChildren();
    parts = new Map();
    failed.value = name === null;
    if (name === null) return;
    try {
        const text = await (await fill.blobOf(name)).text();
        const svg = new DOMParser().parseFromString(text, 'image/svg+xml').documentElement;
        if (svg.localName !== 'svg') throw new Error('not a drawing');
        clean(svg);
        if (!svg.hasAttribute('viewBox')) {
            const px = (side: string) => Number.parseFloat(svg.getAttribute(side) ?? '') || 300;
            svg.setAttribute('viewBox', `0 0 ${px('width')} ${px('height')}`);
        }
        const look = document.createElement('style');
        look.textContent = LOOK;
        root.append(look, document.importNode(svg, true));
        for (const { value } of props.question.choices) {
            const part = root.querySelector(`[id="${CSS.escape(value)}"]`);
            part?.setAttribute('data-choice', value);
            if (part) parts.set(value, part);
        }
        mark();
    } catch {
        failed.value = true;
    }
}

function press(e: MouseEvent) {
    const part = e.composedPath().find((el) => el instanceof Element && el.hasAttribute('data-choice'));
    const value = (part as Element | undefined)?.getAttribute('data-choice');
    if (value) emit('choose', value, props.many ? !props.chosen.has(value) : true);
}

onMounted(() => {
    watch([() => props.question.media.image, () => props.question.choices], ([name]) => void draw(name), {
        immediate: true,
    });
    watch(() => props.chosen, mark);
});
</script>

<template>
    <div class="fill-image-map">
        <div v-show="!failed" ref="host" class="fill-image-map-host" aria-hidden="true" @click="press" />
        <p v-if="failed" class="ui-field-note">{{ t('image_map_missing') }}</p>
        <p v-else class="fill-image-map-said" aria-hidden="true">{{ said || t('image_map_press') }}</p>
    </div>
</template>

<style>
.fill-image-map {
    display: grid;
    gap: var(--kds-space-8);
}

/* Drawings are made for white paper. */
.fill-image-map-host {
    overflow: hidden;
    padding: var(--kds-space-8);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-m);
    background: Canvas;
    color-scheme: light;

    --fill-chosen-part: var(--kds-color-primary);
}

/* On a dark page the first colour is a light one, which would not show on white paper. */
[data-kds-scheme^='dark'] .fill-image-map-host {
    --fill-chosen-part: var(--kds-color-on-primary);
}

.fill-image-map-said {
    min-block-size: 1.5em;
    font-weight: var(--kds-weight-strong);
    text-align: center;
}
</style>
