<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, useTemplateRef, watch } from 'vue';
import { composed } from '@/lib/search';
import { confirm } from '@/ui/dialogs';
import Icon from '@/ui/Icon.vue';
import { iconExpandMore } from '@/ui/icons/icons';
import { showSnack } from '@/ui/snackbar';
import TextField from '@/ui/TextField.vue';
import { useEditor } from '../editor';
import { isName, renameItem, takenNames, type Use, usesOf } from '../model/names';
import type { Item } from '../model/outline';
import { usePlaces } from '../place';
import { useSession } from '../session';
import { titleOf } from '../titles';
import { q } from '../words';
import Notes from './Notes.vue';
import { useField, useFound } from './opened';

// The name by which formulas, the data and other programs know a question. Everything that uses it follows a new one,
// so it changes only when the field is left, not with every letter.
const props = defineProps<{ item: Item }>();
const editor = useEditor();
const session = useSession();
const places = usePlaces();
const found = useFound(() => props.item);

const name = ref(props.item.name);
const wrong = ref<string>();
watch(
    () => [props.item.id, props.item.name] as const,
    ([id, now], [before, old]) => {
        if (id !== before) sayKept(old);
        name.value = now;
        wrong.value = undefined;
    },
);
/** The state of the form in which somebody wrote in the field. */
let turn = editor.turn;
watch(name, () => (turn = editor.turn), { flush: 'sync' });
/** Something was undone, and the field went away with its question. For Chromium it is then left like any other time. */
let undone = false;
onBeforeUnmount(() => {
    undone = turn !== editor.turn;
    sayKept(props.item.name);
});
/** Somebody goes on although the name was refused: it would change back without a word. */
function sayKept(its: string) {
    if (wrong.value) showSnack(q('name_kept', { to: name.value.trim(), name: its }));
}
const published = computed(() => session.published.names.has(props.item.name));

/** The question in between takes the keyboard, which leaves the field once more. */
let asking = false;
async function take() {
    if (asking || undone) return;
    const to = composed(name.value.trim());
    const { id, name: from } = props.item;
    wrong.value = undefined;
    if (to === from) return void (name.value = from);
    if (!isName(to)) return void (wrong.value = q(to ? 'name_wrong' : 'name_empty'));
    if (takenNames(editor.book).has(to)) return void (wrong.value = q('name_taken', { name: to }));
    if (published.value) {
        asking = true;
        const sure = await confirm({
            title: q('name_published_title', { from, to }),
            text: q('name_published_text', { from, to }),
            confirm: q('name_change'),
        });
        asking = false;
        if (!sure) return void (name.value = from);
    }
    editor.change((book) => renameItem(book, id, to));
}
function key(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === 'Enter') {
        // Else the same key also presses the button of the question that may open now.
        e.preventDefault();
        void take();
    } else if (e.key === 'Escape' && name.value !== props.item.name) {
        name.value = props.item.name;
        wrong.value = undefined;
        e.stopPropagation();
    }
}

const uses = computed(() => {
    const seen = new Set<string>();
    return usesOf(editor.book, props.item.name).filter((use) => {
        const place = `${use.id ?? `${use.role} ${use.row}`} ${use.key}`;
        return use.id !== props.item.id && !seen.has(place) && seen.add(place);
    });
});
const titled = (use: Use) => {
    const item = use.id === undefined ? undefined : editor.outline.byId.get(use.id);
    if (item) return titleOf(editor.book, item, editor.language);
    return q(
        use.role === 'settings' ? 'use_settings' : use.role === 'entities' ? 'use_entities' : 'use_choices',
    );
};
const PLACES: Record<string, Parameters<typeof q>[0]> = {
    label: 'set_label',
    hint: 'set_hint',
    guidance_hint: 'set_guidance_hint',
    required: 'set_required',
    required_message: 'set_required_message',
    relevant: 'set_relevant',
    constraint: 'set_constraint',
    constraint_message: 'set_constraint_message',
    calculation: 'set_calculation',
    default: 'set_default',
    parameters: 'set_parameters',
    read_only: 'set_read_only',
    trigger: 'set_trigger',
    repeat_count: 'set_repeat_count',
    choice_filter: 'set_choice_filter',
};
const listed = ref(false);
const list = useId();
/** Changing a wording letter by letter draws no more than this. */
const MOST = 50;

const input = useTemplateRef<{ focus(): void }>('input');
useField(
    () => ['name'],
    () => input.value?.focus(),
);
</script>

<template>
    <div class="q-name">
        <TextField
            ref="input"
            v-model="name"
            code
            :label="q('set_name')"
            :hint="published ? q('name_published') : undefined"
            :error="wrong ?? found.mistake(['name'])"
            autocomplete="off"
            autocapitalize="off"
            spellcheck="false"
            @blur="take"
            @keydown="key"
        />
        <Notes :found="found.at(['name']).filter(({ problem }) => problem.severity !== 'error')" />
        <template v-if="uses.length">
            <button
                type="button"
                class="q-uses-button ui-press"
                :aria-expanded="listed"
                :aria-controls="list"
                @click="listed = !listed"
            >
                {{ q('name_used', { n: uses.length }) }}
                <Icon :icon="iconExpandMore" size="s" />
            </button>
            <ul v-if="listed" :id="list" class="q-uses">
                <li v-for="use in uses.slice(0, MOST)" :key="`${use.role} ${use.row} ${use.key}`">
                    <button type="button" class="ui-press" @click="places.show(use)">
                        <span dir="auto">{{ titled(use) }}</span>
                        <span class="ui-caption ui-muted">{{
                            PLACES[use.key] ? q(PLACES[use.key]!) : use.key
                        }}</span>
                    </button>
                </li>
                <li v-if="uses.length > MOST" class="ui-caption ui-muted">
                    {{ q('group_more', { n: uses.length - MOST }) }}
                </li>
            </ul>
        </template>
    </div>
</template>

<style>
.q-name {
    display: grid;
    justify-items: start;
    gap: var(--kds-space-4);
}

.q-name > .ui-field {
    justify-self: stretch;
}

.q-uses-button {
    display: inline-flex;
    align-items: center;
    gap: var(--kds-space-4);
    min-block-size: var(--ui-control);
    padding-inline: var(--kds-space-4);
    border-radius: var(--kds-radius-s);
    color: var(--kds-color-primary);
    font-size: var(--kds-type-label-size);
}

.q-uses-button[aria-expanded='true'] > .ui-icon {
    transform: rotate(180deg);
}

.q-uses {
    justify-self: stretch;
}

.q-uses > li > button {
    display: grid;
    align-content: center;
    inline-size: 100%;
    min-block-size: var(--ui-row);
    padding: var(--kds-space-4) var(--kds-space-8);
    border-radius: var(--kds-radius-s);
    overflow-wrap: anywhere;
}
</style>
