<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import {
    computed,
    defineAsyncComponent,
    nextTick,
    onBeforeUnmount,
    onMounted,
    provide,
    ref,
    useTemplateRef,
    watch,
} from 'vue';
import { useRouter } from 'vue-router';
import { common } from '@/lib/i18n';
import BottomSheet from '@/ui/BottomSheet.vue';
import Button from '@/ui/Button.vue';
import {
    iconAdd,
    iconArrowBack,
    iconChevronLeft,
    iconChevronRight,
    iconError,
    iconMoreVert,
    iconPlayArrow,
    iconUndo,
    iconWarning,
} from '@/ui/icons/icons';
import IconButton from '@/ui/IconButton.vue';
import Menu from '@/ui/Menu.vue';
import NavTabs from '@/ui/NavTabs.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { moveFocusTo } from '@/ui/use/focus';
import { useMediaQuery } from '@/ui/use/media';
import { onResize } from '@/ui/use/resize';
import { languageFor } from '../forms/schema';
import { actsKey, createActs } from './acts';
import AddQuestion from './AddQuestion.vue';
import { PARTS, useAddress } from './address';
import { endOffer, shownList } from './choices/shown';
import ChoicesPart from './ChoicesPart.vue';
import ConflictDialog from './ConflictDialog.vue';
import { clipIn } from './copying';
import { useDownload } from './download';
import { useEditor } from './editor';
import { pageCommandOf } from './keys';
import KeysHelp from './KeysHelp.vue';
import LanguagesPart from './LanguagesPart.vue';
import { languagesOf } from './model/languages';
import type { Position } from './model/questions';
import { settingOf } from './model/settings';
import { textOf } from './model/sheets';
import OutlineMenu from './OutlineMenu.vue';
import OutlineTree from './OutlineTree.vue';
import { type Part, placesKey, type Places } from './place';
import ProblemList from './ProblemList.vue';
import QuestionPanel from './QuestionPanel.vue';
import SaveState from './SaveState.vue';
import { type Spot, useSession } from './session';
import SettingsPanel from './SettingsPanel.vue';
import SettingsPart from './SettingsPart.vue';
import { isKept } from './titles';
import { b } from './words';

// Everything on the page of the builder. On a wide screen the outline stands beside the open question; on a phone each
// question is a page of its own, with an address, so that "back" leads to the outline.
const props = defineProps<{
    /** What the website calls the form, for one without a title. */
    name: string;
    above: { label: string; to: string }[];
    /** The page with the files, the changes and publishing. */
    draft: string;
}>();

const TryPart = defineAsyncComponent(() => import('./TryPart.vue'));

const editor = useEditor();
const session = useSession();
const router = useRouter();
const wide = useMediaQuery('(min-width: 52.5em)');

const outline = useTemplateRef('outline');
const question = useTemplateRef('question');
const settings = useTemplateRef('settings');
const bar = useTemplateRef<HTMLElement>('bar');
const top = useTemplateRef<HTMLElement>('top');
const menu = useTemplateRef('menu');
const steps = useTemplateRef<HTMLElement>('steps');

// The form is shown in the language that suits the reader, as long as it has that.
const languages = computed(() => languagesOf(editor.book));
const named = languages.value.flatMap((l) => l.name ?? []);
editor.language = languageFor(named, '') || (languages.value[0]?.name ?? null);
watch(languages, (now, before) => {
    if (now.some((l) => l.name === editor.language)) return;
    // It has another name now, or is gone.
    const at = before.findIndex((l) => l.name === editor.language);
    editor.language = (now.length === before.length ? now[at] : now[0])?.name ?? null;
});

const { shown, paged, to, go, leave } = useAddress(editor, wide);
const tabs = computed(() =>
    PARTS.map((part) => ({ to: to(part), label: b(`part_${part}`), current: shown.value === part })),
);
/** The question whose page has just been left, or is open. */
let page = editor.open;
watch(
    () => editor.open,
    (id) => (page = id ?? page),
    { flush: 'sync' },
);
watch(paged, async (on) => {
    if (on) {
        scrollTo(0, 0);
        // Whoever has just added a question goes on with its wording.
        await undisturbed();
        if (document.activeElement === document.body) await moveFocusTo(() => top.value);
    } else if (!wide.value && shown.value === 'questions' && page !== null) {
        await nextTick();
        await outline.value?.focus(page);
        // "Back" also scrolls to where the outline was left, but the question may be another one by now.
        requestAnimationFrame(() => document.activeElement?.scrollIntoView({ block: 'nearest' }));
    }
});
/** Nobody is asked anything yet. */
const empty = computed(() => editor.outline.all.every(isKept));
const here = computed(() => editor.outline.all.findIndex((item) => item.id === editor.open));
// A panel can delete what it shows. Then what has taken its place is next.
let stood = 0;
watch(here, (at) => (stood = at < 0 ? stood : at), { immediate: true });
watch(
    () => editor.open !== null && !editor.item,
    (gone) => {
        const { all } = editor.outline;
        if (gone) editor.open = (wide.value && all[Math.min(stood, all.length - 1)]?.id) || null;
    },
);
const place = computed(() => b('question_of', { at: here.value + 1, of: editor.outline.all.length }));
const beside = (by: number) => editor.outline.all[here.value + by]?.id ?? null;
async function turn(by: number) {
    editor.open = beside(by);
    acts.say(place.value);
    await nextTick();
    if (spent()) top.value?.focus();
}
/** The button that was just pressed can do no more, and would drop the keyboard. */
const spent = () => !!document.activeElement?.matches(':disabled');
async function back(way: 'undo' | 'redo') {
    acts[way]();
    await nextTick();
    if (spent()) steps.value?.querySelector<HTMLElement>('.build-step:enabled')?.focus();
}

/** Resolves once no dialog is open any more: until then the page behind it takes no keyboard. */
const undisturbed = () =>
    new Promise<void>((resolve) => {
        const dialog = document.querySelector('dialog[open]');
        if (!dialog) resolve();
        else dialog.addEventListener('close', () => resolve(), { once: true });
    });

const places: Places = {
    get part() {
        return shown.value === 'try' ? 'questions' : shown.value;
    },
    go: (part: Part) => void go(part),
    async open(id: number, key = 'label', language?: string | null) {
        if (shown.value !== 'questions') await go('questions');
        editor.open = id;
        await Promise.all([undisturbed(), nextTick()]);
        if (key === 'label' || !settings.value?.focus(key, language)) question.value?.focus(key, language);
    },
    async show(spot: Spot) {
        if (spot.id !== undefined) return places.open(spot.id, spot.key, spot.language);
        if (!spot.role || spot.role === 'survey') return;
        const lists = spot.role === 'choices' || spot.role === 'external_choices';
        if (spot.list !== undefined)
            shownList.value = { list: spot.list, ...(spot.choice !== undefined && { choice: spot.choice }) };
        await go(lists ? 'choices' : 'settings');
        await undisturbed();
        if (!lists) document.querySelector<HTMLElement>('.build [aria-invalid="true"]')?.focus();
    },
    add: (at?: Position) => acts.askType(at),
};
provide(placesKey, places);
const acts = createActs(editor, (id) => places.open(id));
provide(actsKey, acts);

/** With the keys somebody wants to go on writing, with the mouse the outline stays at hand. */
function open(id: number, keyboard: boolean) {
    if (keyboard) places.open(id);
    else editor.open = id;
}

const title = computed(() => settingOf(editor.book, 'form_title') || props.name);

const publishing = ref(false);
let gone = false;
onBeforeUnmount(() => (gone = true));
async function publish() {
    publishing.value = true;
    await session.save();
    publishing.value = false;
    // Saving can take minutes, and the person may be at other work by now.
    if (!gone) await router.push(props.draft);
}
const { download } = useDownload();
const help = ref(false);
const listing = ref(false);
function choose(what: string) {
    if (what === 'keys') help.value = true;
    else if (what === 'paste') void acts.paste(null);
    else if (what === 'excel') void download();
}
const mistakes = computed(() => session.problems.some(({ problem }) => problem.severity === 'error'));

/** Dialogs, menus and searches have keys of their own. */
const elsewhere = (at: Element) =>
    shown.value === 'try' || !!at.closest('dialog, [role="menu"], [type="search"]');
/** Before any field takes the Enter in it for its own. */
function early(e: KeyboardEvent) {
    const at = e.target as Element;
    if (pageCommandOf(e) !== 'add' || shown.value !== 'questions' || elsewhere(at)) return;
    e.preventDefault();
    e.stopPropagation();
    const line = at.closest<HTMLElement>('[data-item]');
    acts.askType(line ? Number(line.dataset['item']) : undefined);
}
/** What stood in the field with the keyboard when the form last had the same. */
let taken = '';
const textIn = (at: Element | null) => textOf((at as HTMLInputElement | null)?.value ?? '');
const take = () => (taken = textIn(document.activeElement));
watch(() => editor.turn, take, { flush: 'post' });
/** The list in which Escape was pressed last. Firefox tells the page also of the one that only closes the list. */
let shut: Element | null = null;
function key(e: KeyboardEvent) {
    const at = e.target as Element;
    const twice = shut === at;
    shut = null;
    if (e.defaultPrevented || e.isComposing || elsewhere(at)) return;
    const command = pageCommandOf(e);
    if (command === 'undo' || command === 'redo') {
        // Some fields are read only when they are left. Until then their letters belong to the browser.
        if (at.matches('input, textarea') && textIn(at) !== taken) return;
        acts[command]();
    } else if (e.key === 'Escape' && at.closest('.build-open')) {
        if (at.matches('select') && !twice) return void (shut = at);
        if (paged.value) leave();
        else void outline.value?.focus(editor.open ?? undefined);
    } else return;
    e.preventDefault();
}
/** With nothing in the form yet there is no line to paste at. */
function paste(e: ClipboardEvent) {
    if (!empty.value || shown.value !== 'questions') return;
    if ((e.target as Element).closest('input, textarea, dialog')) return;
    e.preventDefault();
    void acts.paste(null, clipIn(e.clipboardData));
}

let unsized = () => {};
const height = ref(0);
watch(
    bar,
    (el) => {
        unsized();
        unsized = el ? onResize([el], () => (height.value = el.offsetHeight)) : () => {};
    },
    { flush: 'post' },
);
onMounted(() => {
    document.addEventListener('keydown', early, true);
    document.addEventListener('keydown', key);
    document.addEventListener('focusin', take);
    document.addEventListener('paste', paste);
});
onBeforeUnmount(() => {
    unsized();
    endOffer();
    document.removeEventListener('keydown', early, true);
    document.removeEventListener('keydown', key);
    document.removeEventListener('focusin', take);
    document.removeEventListener('paste', paste);
});
</script>

<template>
    <div class="build" :style="{ '--build-bar': `${height}px` }">
        <div v-if="paged" ref="bar" class="build-page-bar">
            <IconButton :icon="iconArrowBack" :label="b('all_questions')" @click="leave" />
            <div class="build-place">
                <h1 ref="top" class="ui-title-s" tabindex="-1">{{ place }}</h1>
                <SaveState />
            </div>
            <IconButton
                :icon="iconChevronLeft"
                :label="common('previous')"
                :disabled="beside(-1) === null"
                @click="turn(-1)"
            />
            <IconButton
                :icon="iconChevronRight"
                :label="common('next')"
                :disabled="beside(1) === null"
                @click="turn(1)"
            />
            <IconButton
                :icon="iconMoreVert"
                :label="common('more_options')"
                aria-haspopup="menu"
                @click="(e: MouseEvent) => menu?.show(editor.open!, e.currentTarget as HTMLElement)"
            />
            <OutlineMenu ref="menu" back />
        </div>
        <template v-else>
            <PageHeader :title="title" :above="above" class="build-head" />
            <div ref="bar" class="build-bar">
                <NavTabs :label="b('parts')" :tabs="tabs" />
                <div class="build-tools">
                    <div ref="steps" class="build-state">
                        <SaveState class="build-saved" />
                        <IconButton
                            v-if="session.problems.length"
                            :icon="mistakes ? iconError : iconWarning"
                            :badge="session.problems.length"
                            :label="b('problems')"
                            :class="mistakes ? 'build-mistakes' : 'build-hints'"
                            aria-haspopup="dialog"
                            @click="listing = true"
                        />
                        <IconButton
                            class="build-step"
                            :icon="iconUndo"
                            :label="common('undo')"
                            :disabled="!editor.canUndo"
                            @click="back('undo')"
                        />
                        <IconButton
                            class="build-step build-redo"
                            :icon="iconUndo"
                            :label="b('redo')"
                            :disabled="!editor.canRedo"
                            @click="back('redo')"
                        />
                        <Menu
                            :items="[
                                { id: 'draft', label: b('draft_page'), to: draft },
                                { id: 'excel', label: b('download_excel') },
                                { id: 'paste', label: b('paste_end') },
                                { id: 'keys', label: b('keys') },
                            ]"
                            @choose="choose"
                        >
                            <template #trigger="{ props: trigger }">
                                <IconButton
                                    v-bind="trigger"
                                    :icon="iconMoreVert"
                                    :label="common('more_options')"
                                />
                            </template>
                        </Menu>
                    </div>
                    <div class="build-ways">
                        <Button v-if="shown !== 'try'" kind="tonal" :icon="iconPlayArrow" :to="to('try')">{{
                            b('try')
                        }}</Button>
                        <Button kind="filled" :busy="publishing" @click="publish">{{ b('publish') }}</Button>
                    </div>
                </div>
            </div>
        </template>

        <TryPart v-if="shown === 'try'" @leave="go('questions')" />
        <ChoicesPart v-else-if="shown === 'choices'" />
        <LanguagesPart v-else-if="shown === 'languages'" />
        <SettingsPart v-else-if="shown === 'settings'" />
        <div v-else-if="empty" class="build-empty">
            <p>{{ b('empty') }}</p>
            <Button kind="filled" :icon="iconAdd" @click="acts.askType()">{{ b('add') }}</Button>
        </div>
        <div v-else-if="paged" class="build-open build-page">
            <QuestionPanel ref="question" :key="editor.open!" />
            <SettingsPanel ref="settings" :key="editor.open!" />
        </div>
        <div v-else class="build-columns">
            <section class="build-outline" :aria-label="b('outline')">
                <OutlineTree ref="outline" :languages="languages" :switch="!wide" @open="open" />
                <div class="build-add">
                    <Button block kind="tonal" :icon="iconAdd" @click="acts.askType()">{{ b('add') }}</Button>
                </div>
            </section>
            <template v-if="wide && editor.item">
                <div class="build-open build-question">
                    <QuestionPanel ref="question" :key="editor.open!" />
                </div>
                <div class="build-open build-settings">
                    <SettingsPanel ref="settings" :key="editor.open!" />
                </div>
            </template>
        </div>

        <AddQuestion />
        <ConflictDialog />
        <KeysHelp v-model:open="help" />
        <BottomSheet v-model:open="listing" :title="b('problems')">
            <ProblemList @go="((listing = false), places.show($event))" />
        </BottomSheet>
        <p class="ui-visually-hidden" role="status">{{ acts.said }}</p>
    </div>
</template>

<style>
.build-head.ui-page-head {
    margin-block-end: var(--kds-space-8);
}

/* What is always at hand: the parts of the form, whether it is saved, and the way on. */
.build-bar {
    display: flex;
    flex-wrap: wrap-reverse;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-4) var(--kds-space-24);
    margin-block-end: var(--kds-space-16);
    border-block-end: 1px solid var(--kds-color-divider);
    background: var(--kds-color-surface);
}

.build-bar > .ui-tabs {
    align-self: flex-start;
    min-inline-size: 0;
    /* The last one can be pressed a little beside its word. */
    padding-inline-end: var(--kds-space-8);
    border-block-end: 0;
}

.build-tools,
.build-state,
.build-ways {
    display: flex;
    align-items: center;
    gap: var(--kds-space-4);
}

.build-tools {
    flex-wrap: wrap;
    gap: var(--kds-space-4) var(--kds-space-16);
    padding-block: var(--kds-space-8);
}

.build-ways {
    gap: var(--kds-space-8);
}

@media (max-width: 52.49em) {
    .build-tools {
        flex: 1 0 100%;
        padding-block: 0 var(--kds-space-4);
    }

    .build-state,
    .build-ways {
        flex: 1 0 100%;
        flex-wrap: wrap;
        max-inline-size: 100%;
    }

    /* The word takes two lines before a button goes to the next one. */
    .build-state {
        gap: 0;
    }

    .build-saved {
        flex: 1 1 6rem;
        min-inline-size: min-content;
    }

    .build-ways > .ui-button {
        flex: 1;
    }
}

.build-redo .ui-icon {
    transform: scaleX(-1);
}

.build-mistakes.ui-icon-button {
    color: var(--kds-color-error);
}

.build-hints.ui-icon-button {
    color: var(--kds-color-warning);
}

.build-empty {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-16);
    padding-block: var(--kds-space-32);
}

.build-outline {
    display: flex;
    flex-direction: column;
    min-inline-size: 0;
}

.build-add {
    position: sticky;
    inset-block-end: var(--ui-bottom-bar, 0px);
    padding-block: var(--kds-space-8);
    background: var(--kds-color-surface);
}

.build-open {
    min-inline-size: 0;
}

.build-page {
    display: grid;
    gap: var(--kds-space-24);
}

.build-page-bar {
    position: sticky;
    inset-block-start: 0;
    z-index: 10;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-4);
    margin-block: calc(-1 * var(--kds-space-16)) var(--kds-space-16);
    margin-inline: calc(-1 * var(--ui-gutter));
    padding-block: var(--kds-space-4);
    padding-inline: var(--kds-space-4);
    border-block-end: 1px solid var(--kds-color-divider);
    background: var(--kds-color-surface);
}

/* With large letters the buttons have a line of their own. */
.build-place {
    flex: 1 1 8em;
    min-inline-size: 0;
}

/* Begins where the words above it begin. */
.build-place > .save-state {
    margin-inline-start: calc(-1 * var(--kds-space-8));
}

.build-place .ui-button {
    padding-inline: var(--kds-space-8);
    text-align: start;
}

/* The lines of the outline are never below what stays at the edges of the screen. */
.build .outline-row {
    scroll-margin-block: 5rem 9rem;
}

@media (min-width: 52.5em) {
    .build-bar {
        position: sticky;
        inset-block-start: 0;
        z-index: 10;
    }

    .build-columns {
        display: grid;
        grid-template-columns: minmax(16rem, 20rem) minmax(0, 1fr);
        grid-template-rows: auto 1fr;
        align-items: start;
        gap: var(--kds-space-24);
        min-block-size: calc(100dvh - var(--build-bar) - 9rem);
    }

    /* The lines between the columns are as long as the page, not as what is in them. */
    .build-columns::before {
        content: '';
        grid-area: 1 / 1 / span 2;
        align-self: stretch;
        justify-self: end;
        inline-size: 1px;
        background: var(--kds-color-divider);
    }

    /* The outline and the settings scroll by themselves and stay beside the question. */
    .build-outline {
        position: sticky;
        inset-block-start: calc(var(--build-bar) + var(--kds-space-16));
        grid-row: 1 / span 2;
        max-block-size: calc(100dvh - var(--build-bar) - var(--kds-space-16));
        grid-column: 1;
        padding-inline-end: var(--kds-space-12);
    }

    .build-outline > .outline {
        flex: 1;
    }

    .build .outline-scroll {
        flex: 1;
        overflow-y: auto;
        overscroll-behavior: contain;
        margin-inline: calc(-1 * var(--kds-space-4));
        padding-inline: var(--kds-space-4);
    }

    .build .outline-row {
        scroll-margin-block: 3rem;
    }

    .build-question,
    .build-settings {
        grid-column: 2;
    }
}

@media (min-width: 75em) {
    .build-columns {
        grid-template-columns: minmax(16rem, 20rem) minmax(0, 1fr) minmax(18rem, 22.5rem);
    }

    .build-columns::after {
        content: '';
        grid-area: 1 / 3 / span 2;
        align-self: stretch;
        inline-size: 1px;
        background: var(--kds-color-divider);
    }

    .build-settings {
        position: sticky;
        inset-block-start: calc(var(--build-bar) + var(--kds-space-16));
        grid-area: 1 / 3 / span 2;
        max-block-size: calc(100dvh - var(--build-bar) - var(--kds-space-16));
        overflow-y: auto;
        overscroll-behavior: contain;
        padding-inline-start: var(--kds-space-24);
    }
}
</style>
