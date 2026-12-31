<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import {
    computed,
    nextTick,
    onBeforeUnmount,
    onBeforeUpdate,
    onMounted,
    onUpdated,
    ref,
    useTemplateRef,
    watch,
} from 'vue';
import { common, locale } from '@/lib/i18n';
import { plain } from '@/lib/search';
import { iconClose, iconDelete, iconLanguage, iconMoreVert, iconUnfoldMore } from '@/ui/icons/icons';
import IconButton from '@/ui/IconButton.vue';
import Menu from '@/ui/Menu.vue';
import SearchField from '@/ui/SearchField.vue';
import { useMediaQuery } from '@/ui/use/media';
import { useActs } from './acts';
import { clipIn, giveClip } from './copying';
import { INDENT, useDragging } from './dragging';
import { useEditor } from './editor';
import { type Command, commandOf, isLetter } from './keys';
import type { Language } from './model/languages';
import type { Line, Way } from './model/moving';
import { problemsById } from './model/problems';
import { canMove } from './model/questions';
import { sheetOf } from './model/sheets';
import { rootsOf } from './model/tree';
import { infoOf } from './model/types';
import OutlineMenu from './OutlineMenu.vue';
import OutlineRow from './OutlineRow.vue';
import { useSession } from './session';
import { signsOf, titleOf, wordingOf } from './titles';
import { typeName } from './typeWords';
import { b } from './words';

// The outline of the form: all its questions, groups and repeats as a tree.
const { languages } = defineProps<{
    languages: readonly Language[];
    /** The language can be changed here, because no question is beside it with a switch of its own. */
    switch?: boolean;
}>();
const emit = defineEmits<{
    /** Somebody wants to change this one: with a click, or with Enter, and then `keyboard` is true. */
    open: [id: number, keyboard: boolean];
}>();

const editor = useEditor();
const session = useSession();
const acts = useActs();
const list = useTemplateRef<HTMLElement>('list');
const menu = useTemplateRef('menu');
const touch = useMediaQuery('(pointer: coarse)');

/** The line that had the keyboard last, and the one below the mouse. */
const last = ref<number | null>(null);
const over = ref<number | null>(null);
const shown = computed(() => new Set(acts.lines.map((line) => line.item.id)));
/** Where Tab leads. */
const here = computed(
    () =>
        [last.value, editor.open].find((id) => id !== null && shown.value.has(id)) ??
        acts.lines[0]?.item.id ??
        null,
);

const { drag, press } = useDragging({
    list: () => list.value,
    outline: () => editor.outline,
    lines: () => acts.lines,
    taken: (id) => new Set(acts.about(id)),
    allowed: (ids, to) =>
        canMove(
            editor.book,
            rootsOf(editor.outline, [...ids]).map((item) => item.id),
            to,
        ),
    unfold: (id) => acts.fold(id, false),
    drop: (ids, to) => acts.move([...ids], to),
});

const problems = computed(() => {
    const all = new Map<number, { mistakes: number; hints: number }>();
    for (const [id, found] of problemsById(session.problems)) {
        const mistakes = found.filter(({ problem }) => problem.severity === 'error').length;
        all.set(id, { mistakes, hints: found.length - mistakes });
    }
    return all;
});
const survey = computed(() => sheetOf(editor.book, 'survey')!);
const code = computed(() => languages.find((l) => l.name === editor.language)?.code || undefined);

/** What changes about a line while its row in the form stays as it is. */
function stateOf({ item, at, of, open }: Line) {
    const { id } = item;
    return {
        depth: item.depth,
        at,
        of,
        open: item.children.length || item.kind !== 'question' ? open : undefined,
        here: here.value === id,
        current: editor.open === id,
        chosen: acts.chosen.has(id),
        choosing: acts.choosing,
        away: acts.cut.has(id) || !!drag.value?.ids.has(id),
        target: drag.value?.lands?.into === id,
        mistakes: problems.value.get(id)?.mistakes ?? 0,
        hints: problems.value.get(id)?.hints ?? 0,
        tools: (touch.value ? 'touch' : over.value === id || editor.open === id ? 'mouse' : 'none') as
            'none' | 'mouse' | 'touch',
    };
}
/** A line is drawn again only when one of these is another one: with a letter typed, one of a thousand is. */
const reasons = (line: Line) => [
    ...Object.values(stateOf(line)),
    line.item.kind,
    survey.value.rows[line.item.row],
    survey.value.columns,
    editor.language,
    code.value,
    locale.value,
];
function viewOf(line: Line) {
    const { item } = line;
    const { book, language } = editor;
    const info = infoOf(item);
    return {
        ...stateOf(line),
        ...signsOf(survey.value, item),
        id: item.id,
        title: titleOf(book, item, language),
        worded: !!wordingOf(book, item, language),
        language: code.value,
        icon: info.icon,
        type: typeName(item.type),
        quiet: !info.asks,
        disabled: item.disabled,
    };
}

const rowOf = (id: number) => list.value?.querySelector<HTMLElement>(`[data-item="${id}"]`);
const lineAt = (e: Event): number | null => {
    const row = (e.target as Element).closest<HTMLElement>('[data-item]');
    return row ? Number(row.dataset['item']) : null;
};

async function focus(id = here.value) {
    if (id === null) return;
    last.value = id;
    await nextTick();
    rowOf(id)?.focus();
}
watch(
    () => acts.goal,
    (goal) => goal && focus(goal.id),
);
// A line that is moved on the page loses the keyboard, and one that goes takes it along.
let held: number | null = null;
onBeforeUpdate(() => {
    const at = document.activeElement?.closest<HTMLElement>('[data-item]');
    held = at && list.value?.contains(at) ? Number(at.dataset['item']) : null;
});
onUpdated(() => {
    if (held === null || document.activeElement !== document.body) return;
    const row = rowOf(held) ?? (here.value === null ? null : rowOf(here.value));
    row?.focus();
});
// The line of the open question is in sight, however it was opened.
const reveal = async (block: ScrollLogicalPosition) => {
    await nextTick();
    if (editor.open !== null) rowOf(editor.open)?.scrollIntoView({ block });
};
watch(
    () => editor.open,
    () => reveal('nearest'),
);
onMounted(() => reveal('center'));

/** Where selecting a stretch of lines began. */
let start: number | null = null;
function selectTo(id: number, from: number) {
    start ??= from;
    const [a, z] = [start, id].map((x) => acts.lines.findIndex((line) => line.item.id === x));
    if (a! < 0) start = id;
    const all = acts.lines.slice(Math.min(a!, z!), Math.max(a!, z!) + 1);
    acts.choose(all.map((line) => line.item.id));
}
function toggle(id: number) {
    start = id;
    const chosen = new Set(acts.chosen);
    if (!chosen.delete(id)) chosen.add(id);
    acts.choose(chosen);
    if (!chosen.size) acts.choosing = false;
}

function click(e: MouseEvent) {
    const id = lineAt(e);
    if (id === null) return;
    const what = (e.target as Element).closest<HTMLElement>('[data-do]')?.dataset['do'];
    if (what === 'fold') return acts.fold(id, !acts.folded.has(id));
    if (what === 'add') return acts.askType(id);
    if (what === 'menu') return openMenu(id, e.target as Element);
    if (e.shiftKey) return selectTo(id, here.value ?? id);
    if (e.ctrlKey || e.metaKey || acts.choosing) return toggle(id);
    start = null;
    acts.leave();
    emit('open', id, false);
}
function down(e: PointerEvent) {
    const id = lineAt(e);
    if (id === null) return;
    const part = (e.target as Element).closest<HTMLElement>('[data-do]')?.dataset['do'];
    if (part === 'drag' || (!part && e.pointerType === 'mouse')) press(e, id);
}
/** Only a mouse can be above a line without pressing it. */
function hover(e: PointerEvent) {
    if (e.pointerType === 'mouse') over.value = lineAt(e);
}

function openMenu(id: number, from?: Element) {
    const button = from?.closest('button') ?? rowOf(id);
    if (button) menu.value?.show(id, button as HTMLElement);
}
function rightClick(e: MouseEvent) {
    const id = lineAt(e);
    if (id === null) return;
    e.preventDefault();
    openMenu(id);
}

const MOVES: Partial<Record<Command, number>> = {
    next: 1,
    previous: -1,
    'choose-next': 1,
    'choose-previous': -1,
};

function key(e: KeyboardEvent) {
    const id = lineAt(e);
    if (id === null || (e.target !== rowOf(id) && [' ', 'Enter'].includes(e.key))) return;
    const beginning = typedWith(e);
    if (beginning !== undefined) {
        e.preventDefault();
        return find(beginning, id);
    }
    const command = commandOf(e);
    if (!command || (command === 'leave' && !acts.leave())) return;
    e.preventDefault();
    e.stopPropagation();
    const at = acts.lines.findIndex((line) => line.item.id === id);
    const { item, open } = acts.lines[at]!;
    const go = (i: number) =>
        void focus(acts.lines[Math.max(0, Math.min(i, acts.lines.length - 1))]!.item.id);
    const by = MOVES[command];
    if (by) {
        const next = acts.lines[at + by];
        if (!next) return;
        if (command.startsWith('choose')) selectTo(next.item.id, id);
        else start = null;
        go(at + by);
    } else if (command === 'first') go(0);
    else if (command === 'last') go(Infinity);
    else if (command === 'unfold') {
        if (open === false) acts.fold(id, false);
        else if (open && item.children.length) go(at + 1);
    } else if (command === 'fold') {
        if (open && item.children.length) acts.fold(id, true);
        else if (item.parent) void focus(item.parent.id);
    } else if (command === 'open') emit('open', id, true);
    else if (command === 'choose') toggle(id);
    else if (command === 'choose-all') acts.choose(shown.value);
    else if (command === 'menu') openMenu(id);
    else if (command === 'duplicate' || command === 'remove') acts[command](acts.about(id));
    else if (command !== 'leave') acts.step(acts.about(id), command as Way);
}

let typed = '';
let typedAt = 0;
/**
 * What somebody has typed so far of how a line begins, with this key; undefined when the key means something else. In
 * the middle of that a space belongs to it, and Backspace takes a letter back: keyboards for Bangla do so by themselves.
 */
function typedWith(e: KeyboardEvent): string | undefined {
    const going = Date.now() - typedAt < 700;
    const before = going ? typed : '';
    if (isLetter(e)) return before + e.key;
    if (!going || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return undefined;
    if (e.key === 'Backspace') return before.slice(0, -1);
    return before && e.key === ' ' ? `${before} ` : undefined;
}
/** Goes to the next line that begins with this. */
function find(beginning: string, from: number) {
    typed = beginning;
    typedAt = Date.now();
    if (!typed) return;
    const { lines } = acts;
    const at = lines.findIndex((line) => line.item.id === from) + (typed.length > 1 ? 0 : 1);
    for (let i = 0; i < lines.length; i++) {
        const { item } = lines[(at + i) % lines.length]!;
        if (plain(titleOf(editor.book, item, editor.language)).startsWith(plain(typed)))
            return void focus(item.id);
    }
}

/** The keyboard is on a line, and no text is marked anywhere that somebody could want to copy. */
const onLine = (): number | null => {
    const at = document.activeElement;
    const row = at && list.value?.contains(at) ? at.closest<HTMLElement>('[data-item]') : null;
    return row && !getSelection()?.toString() ? Number(row.dataset['item']) : null;
};
// The browser sends these to the page as a whole when no text is marked.
function clipboard(e: ClipboardEvent) {
    const id = onLine();
    if (id === null) return;
    if (e.type === 'paste') {
        e.preventDefault();
        return void acts.paste(id, clipIn(e.clipboardData));
    }
    const ids = acts.about(id);
    giveClip(e, acts.clip(ids));
    acts.copied(ids, e.type === 'cut');
}
/** Safari asks first whether there is anything to copy, or a place to paste to. */
const willing = (e: Event) => {
    if (onLine() !== null) e.preventDefault();
};
const KINDS = ['copy', 'cut', 'paste'] as const;
onMounted(() => {
    for (const kind of KINDS) {
        document.addEventListener(kind, clipboard);
        document.addEventListener(`before${kind}`, willing);
    }
});
onBeforeUnmount(() => {
    for (const kind of KINDS) {
        document.removeEventListener(kind, clipboard);
        document.removeEventListener(`before${kind}`, willing);
    }
});

const tongue = useTemplateRef<{ close: () => void }>('tongue');
function speak(name: string) {
    editor.language = name || null;
    tongue.value?.close();
}

/** Room for the arrows that fold, which a form without groups does not need. */
const arrows = computed(() => acts.lines.some((line) => line.open !== undefined));
const groups = computed(() => editor.outline.all.some((item) => item.children.length));
const several = computed(() => acts.choosing || acts.chosen.size > 1);

defineExpose({
    /** Puts the keyboard at an item, or where it was last. */
    focus,
});
</script>

<template>
    <div class="outline">
        <div v-if="several" class="outline-head outline-selected">
            <IconButton
                :icon="iconClose"
                :label="common('selection_clear')"
                small
                @click="(acts.leave(), focus())"
            />
            <span class="outline-count" role="status">{{ common('selected', { n: acts.chosen.size }) }}</span>
            <IconButton
                :icon="iconDelete"
                :label="common('delete')"
                small
                :disabled="!acts.chosen.size"
                @click="acts.remove([...acts.chosen])"
            />
            <IconButton
                :icon="iconMoreVert"
                :label="b('selected_menu')"
                small
                aria-haspopup="menu"
                :disabled="!acts.chosen.size"
                @click="(e: MouseEvent) => openMenu([...acts.chosen][0]!, e.currentTarget as Element)"
            />
        </div>
        <div v-else class="outline-head">
            <SearchField v-model="acts.search" :label="b('search')" :wait="150" />
            <Menu
                v-if="$props.switch && languages.length > 1"
                ref="tongue"
                :label="b('language_shown')"
                :items="
                    languages.map((l) => ({
                        id: l.name ?? '',
                        label: l.title || b('language_none'),
                        checked: l.name === editor.language,
                    }))
                "
                @choose="speak"
            >
                <template #trigger="{ props: trigger }">
                    <IconButton v-bind="trigger" :icon="iconLanguage" :label="b('language_shown')" small />
                </template>
            </Menu>
            <IconButton
                v-if="groups && !acts.search"
                :icon="iconUnfoldMore"
                :label="b(acts.folded.size ? 'unfold_all' : 'fold_all')"
                small
                @click="acts.foldAll(!acts.folded.size)"
            />
        </div>
        <div class="outline-scroll">
            <p v-if="acts.search && !acts.lines.length" class="ui-muted">{{ common('no_match') }}</p>
            <div
                v-else
                ref="list"
                class="outline-list"
                role="tree"
                aria-multiselectable="true"
                :aria-label="b('outline')"
                :style="{ '--outline-indent': `${INDENT}px`, '--outline-arrow': arrows ? '1.125rem' : '4px' }"
                @click="click"
                @contextmenu="rightClick"
                @keydown="key"
                @pointerdown="down"
                @pointerover="hover"
                @pointerleave="over = null"
                @focusin="(e) => (last = lineAt(e))"
            >
                <OutlineRow
                    v-for="line in acts.lines"
                    :key="line.item.id"
                    v-memo="reasons(line)"
                    v-bind="viewOf(line)"
                />
                <div
                    v-if="drag?.lands && drag.lands.into === undefined"
                    class="outline-line"
                    aria-hidden="true"
                    :style="{ '--depth': drag.lands.depth, insetBlockStart: `${drag.lands.top}px` }"
                />
            </div>
        </div>
        <OutlineMenu ref="menu" several />
        <div
            v-if="drag"
            class="outline-ghost"
            aria-hidden="true"
            :style="{ insetBlockStart: `${drag.y + 12}px`, left: `${drag.x + 12}px` }"
        >
            {{
                drag.ids.size > 1
                    ? common('selected', { n: drag.ids.size })
                    : titleOf(editor.book, editor.outline.byId.get([...drag.ids][0]!), editor.language)
            }}
        </div>
    </div>
</template>

<style>
.outline {
    display: flex;
    flex-direction: column;
    min-block-size: 0;
}

.outline-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-4);
    padding-block-end: var(--kds-space-8);
}

.outline-head > .ui-search {
    flex: 1 1 9rem;
}

.outline-selected {
    min-block-size: calc(var(--ui-control) + var(--kds-space-8));
}

.outline-count {
    flex: 1;
    font-weight: var(--kds-weight-strong);
}

.outline-list {
    position: relative;
}

/* Where what is being dragged would land. */
.outline-line {
    position: absolute;
    inset-inline: calc(var(--depth) * var(--outline-indent) + 6px) 0;
    block-size: 0;
    margin-block-start: -1px;
    border-block-start: 2px solid var(--kds-color-primary);
    pointer-events: none;
}

.outline-line::before {
    content: '';
    position: absolute;
    inset-block-start: -5px;
    inset-inline-start: -4px;
    inline-size: 8px;
    block-size: 8px;
    border-radius: 50%;
    background: var(--kds-color-primary);
}

.outline-ghost {
    position: fixed;
    z-index: 60;
    overflow: hidden;
    max-inline-size: 16rem;
    padding: var(--kds-space-8) var(--kds-space-12);
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-m);
    background: var(--kds-elevation-e2-surface);
    box-shadow: var(--ui-shadow-over);
    font-size: var(--ui-ink-size);
    text-overflow: ellipsis;
    white-space: nowrap;
    pointer-events: none;
}
</style>
