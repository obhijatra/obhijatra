<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, provide, ref, useTemplateRef, watch } from 'vue';
import type {
    AnyFormNode,
    Draft,
    Finished,
    FormDefinition,
    FormSession,
    Question,
    Repeat,
    RepeatInstance,
} from '@/engine/types';
import { common } from '@/lib/i18n/common';
import { errorText, hasWords } from '@/lib/i18n/errors';
import { formatPercent, formatTime } from '@/lib/i18n/format';
import ActionBar from '@/ui/ActionBar.vue';
import AppBar from '@/ui/AppBar.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import Dialog from '@/ui/Dialog.vue';
import ErrorSummary from '@/ui/ErrorSummary.vue';
import Icon from '@/ui/Icon.vue';
import IconButton from '@/ui/IconButton.vue';
import {
    iconArrowBack,
    iconArrowForward,
    iconBackspace,
    iconCheck,
    iconCheckCircle,
    iconContrast,
    iconDelete,
    iconFormatSize,
    iconHelp,
    iconMoreVert,
    iconSave,
    iconToc,
    iconTranslate,
    iconUndo,
} from '@/ui/icons/icons';
import type { MenuItem } from '@/ui/menu';
import Menu from '@/ui/Menu.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import { scheme, setAppearance } from '@/ui/theme/theme';
import { focusable } from '@/ui/use/focus';
import { Fill, FILL } from './context';
import { useAutosave, useBackButton, useSwipe } from './device';
import { languageName, speechOf } from './language';
import type { TileSource } from './map/project';
import ContentsSheet from './parts/ContentsSheet.vue';
import EndOfForm from './parts/EndOfForm.vue';
import { FaultLine } from './parts/FaultLine';
import FillFrame from './parts/FillFrame.vue';
import { FormText } from './parts/FormText';
import MediaBlock from './parts/MediaBlock.vue';
import MenuSheets from './parts/MenuSheets.vue';
import NodeList from './parts/NodeList.vue';
import QuestionBox from './parts/QuestionBox.vue';
import RepeatOverview from './parts/RepeatOverview.vue';
import RequestPage from './parts/RequestPage.vue';
import { answerText, elementOf, entryName, entryTitle, nameOf, questionsIn } from './tree';
import { type FillKey, t } from './wording';

/** A record that came back to be changed. */
export interface Correction {
    /** What the reviewer wrote. */
    readonly note: string;
    readonly by?: string;
    /** Paths or fields of the questions it is about. */
    readonly questions?: readonly string[];
}

const props = withDefaults(
    defineProps<{
        form: FormDefinition;
        session: FormSession;
        /** Gives a file that came with the form, as `loadForm` had it. */
        files: (name: string) => Promise<Blob | string | null>;
        /**
         * `public`: people answering for themselves. `preview`: trying a form out; nothing is kept.
         * `office`: correcting a record that has arrived.
         */
        purpose?: 'collect' | 'public' | 'preview' | 'office' | undefined;
        /** Whose record it is, under the title: "Rahima Khatun's household". */
        note?: string | undefined;
        correction?: Correction | undefined;
        /** Shows how far one has come. Without this only the public form does. */
        progress?: boolean | undefined;
        /** The largest file an answer may be. The server takes no more than 500 MiB. */
        maxFileBytes?: number | undefined;
        /** The ground of the maps, from an offline map file. */
        tiles?: TileSource | null | undefined;
        /** Lets people swipe from question to question. */
        swipe?: boolean | undefined;
        /** Stays inside the box it is put in, instead of filling the window. */
        embedded?: boolean | undefined;
        /** Is awaited: the menu says "saved" only when this has succeeded. */
        onSave?: ((draft: Draft) => unknown) | undefined;
        /**
         * Is awaited: the form ends only when this has succeeded. When it rejects with an AbortError the
         * person has thought better of it, and the form goes on without a message.
         */
        onFinalise?: ((record: Finished) => unknown) | undefined;
        /** Deletes the draft. Without it the form cannot be discarded. */
        onDiscard?: (() => unknown) | undefined;
        /** Makes the draft what it was when it was opened, for one that was there before. */
        onRevert?: (() => unknown) | undefined;
    }>(),
    { purpose: 'collect', progress: undefined, maxFileBytes: 100_000_000, tiles: null },
);
const emit = defineEmits<{
    /** The person is done here, whether or not the form was finalised. Everything has been saved. */
    leave: [];
}>();
defineSlots<{
    /** After finalising, instead of our own words. */
    finished?(props: { record: Finished }): unknown;
    /** What to do when stuck: whom to call. */
    help?(): unknown;
}>();

const { form, session } = props;
const languages = computed(() => form.languages.filter((l) => l.name !== ''));
const speech = computed(() => speechOf(form.languages, session.language));

const openedAt = Date.now();
/** Something has been answered, changed or taken out since then. */
const altered = ref(false);
const fill = new Fill({
    form,
    session,
    speech,
    files: props.files,
    maxFileBytes: props.maxFileBytes,
    tiles: props.tiles,
    goOn: () => void next(),
    changed: () => {
        altered.value = true;
        save.soon();
    },
});
provide(FILL, fill);

// ---- Saving ----

const record = ref<Finished | null>(null);
let gone = false;
/** The finished record is on its way out. A draft that is saved now would only get in its way. */
let ending = false;
const save = useAutosave(() => {
    if (!props.onSave || record.value || ending || gone) return;
    return props.onSave(session.save());
});

function hidden() {
    if (document.visibilityState !== 'hidden' || gone || record.value) return;
    void fill.flush();
    void save.now();
}

/** Without a place to save drafts, answers are lost with the page. */
function closing(e: BeforeUnloadEvent) {
    if (props.onSave || props.purpose === 'preview' || record.value || session.summary.answered === 0) return;
    e.preventDefault();
}
onMounted(() => {
    document.addEventListener('visibilitychange', hidden);
    addEventListener('beforeunload', closing);
});
onBeforeUnmount(() => {
    gone = true;
    document.removeEventListener('visibilitychange', hidden);
    removeEventListener('beforeunload', closing);
    fill.close();
});

// ---- Where we are ----

/** Whether the request to change something is on screen rather than a page of the form. */
const atRequest = ref(props.correction !== undefined);
/** In a correction: going through the whole form, not only to what the request is about. */
const browsing = ref(props.correction === undefined);
const page = computed(() => session.page);
const place = computed(() => {
    if (record.value) return 'finished';
    if (atRequest.value) return 'request';
    return page.value ? 'page' : 'end';
});
const placeId = computed(() => (place.value === 'page' ? `page ${page.value?.id}` : place.value));

const asked = computed(() =>
    (props.correction?.questions ?? []).flatMap((path) => {
        const node = session.find(path);
        return node ? questionsIn(node) : [];
    }),
);
const before = new Map(asked.value.map((q) => [q.id, answerText(q)]));

const sections = computed(
    () => session.nodes.filter((n) => n.kind === 'group' || n.kind === 'repeat').length,
);

/** "Section 2 of 3 · Household member 2 of 4 · Question 5" */
const position = computed(() => {
    const now = page.value;
    if (!now) return '';
    const { section, question } = now.number;
    const parts: string[] = [];
    if (section !== null && sections.value > 1)
        parts.push(t('section_of', { n: section, of: sections.value }));
    for (const node of [...now.trail, ...(now.node ? [now.node] : [])]) {
        if (node.kind !== 'instance') continue;
        const { length } = node.parent.instances;
        parts.push(t('entry_of', { label: entryName(node.parent), n: node.position, of: length }));
    }
    if (question !== null) parts.push(t('question_n', { n: question }));
    return parts.join(' · ');
});
/** The names of the groups a question stands in, which the question alone does not tell. */
const around = computed(() =>
    (page.value?.trail ?? []).flatMap((node) => {
        if (node.kind === 'instance') {
            // Its place in the list is said already; what is left is a name of its own, such as "Rahima".
            const title = node.label?.plain;
            return title && title !== entryName(node.parent) ? [title] : [];
        }
        return node.label?.plain && node.kind === 'group' ? [node.label.plain] : [];
    }),
);

const root = useTemplateRef<HTMLElement>('root');
const summary = useTemplateRef<{ focus(): Promise<void> }>('summary');
const end = useTemplateRef<{ focusProblems(): void }>('end');
const direction = ref<'forward' | 'back'>('forward');
/** Set when Next was refused on this page. */
const refused = ref(false);
/** The question to put the focus on at the next page, and whether to go on to its field. */
let aim: { question: Question; field: boolean } | null = null;

const controlOf = (element: Element | null | undefined) =>
    element?.querySelector<HTMLElement>(
        '.fill-input, .fill-area, :checked, input:not([hidden], [tabindex="-1"]), select, textarea, button:not(.fill-disclosure-button)',
    );

/** The words of the question first, so that screen readers begin with them; the field after a problem. */
async function arrive() {
    await nextTick();
    const target = aim && document.getElementById(elementOf(aim.question));
    const heading = root.value?.querySelector<HTMLElement>('[data-fill-focus]');
    if (aim?.field && target) await focusField(target);
    else if (target && page.value?.kind !== 'question') {
        target.scrollIntoView({ block: 'start' });
        controlOf(target)?.focus({ preventScroll: true });
    } else {
        heading?.focus({ preventScroll: true });
        const scroller = root.value?.closest('.fill-frame-scroll');
        if (scroller) scroller.scrollTop = 0;
        else scrollTo(0, 0);
    }
    aim = null;
}

async function focusField(element: Element) {
    // Controls that are fetched when first needed may not be there yet.
    for (let tries = 0; tries < 20 && !controlOf(element); tries++)
        await new Promise((r) => setTimeout(r, 50));
    const control = controlOf(element);
    control?.focus();
    if (control instanceof HTMLInputElement && control.type === 'text') {
        control.setSelectionRange(control.value.length, control.value.length);
    }
    element.scrollIntoView({ block: 'nearest' });
}

watch(placeId, () => {
    refused.value = false;
    fill.current.value = page.value?.kind === 'question' ? (page.value.questions[0] ?? null) : null;
    void arrive();
});
onMounted(() => {
    // Beside other things on a page, a form that opens must not take the keyboard away from them.
    if (!props.embedded) void arrive();
});

// ---- Moving ----

let busy = false;

/** One press never does two things, however fast a finger is. */
async function once(work: () => unknown) {
    // What is answered while the record is being finished would be in no record at all.
    if (busy || finishing.value) return;
    busy = true;
    try {
        await fill.flush();
        await work();
    } finally {
        busy = false;
    }
}

const pageProblems = computed(() =>
    (page.value?.questions ?? []).flatMap((question) => {
        const fault = fill.faultOf(question);
        return fault ? [{ field: elementOf(question), text: nameOf(question), fault }] : [];
    }),
);
const adding = ref<Repeat | null>(null);

function refuse() {
    refused.value = true;
    const [question] = page.value?.questions ?? [];
    if (page.value?.kind === 'question' && question) {
        void nextTick(() => {
            const element = document.getElementById(elementOf(question));
            if (element) void focusField(element);
        });
    } else void nextTick(() => summary.value?.focus());
}

function advance(leave?: Repeat) {
    const now = page.value;
    if (!now) return;
    direction.value = 'forward';
    if (now.questions.some((q) => fill.unread.has(q.id))) {
        for (const question of now.questions) fill.check(question);
        return refuse();
    }
    const move = session.next(leave ? { leave } : {});
    if (!move.moved && move.reason === 'problems') refuse();
    else if (!move.moved) adding.value = move.repeat;
    else save.soon();
}
const next = () => once(() => advance());

const previous = () =>
    once(() => {
        direction.value = 'back';
        if (session.isFirst && props.correction) atRequest.value = true;
        else if (session.isFirst) return leave();
        session.previous();
        save.soon();
    });

function goTo(node: AnyFormNode | 'end', field = false) {
    return once(() => {
        aim = node !== 'end' && node.kind === 'question' ? { question: node, field } : null;
        direction.value = 'forward';
        const was = placeId.value;
        atRequest.value = false;
        session.goTo(node);
        save.soon();
        // Already there: nothing changes that would move the focus.
        if (placeId.value === was) void arrive();
    });
}

/** The first page of an entry. */
const openEntry = (entry: RepeatInstance) => goTo(entry);

const addEntry = (repeat: Repeat) =>
    once(() => {
        adding.value = null;
        const entry = repeat.add();
        fill.changed();
        direction.value = 'forward';
        session.goTo(entry);
    });

function answerAdding(yes: boolean) {
    const repeat = adding.value;
    adding.value = null;
    if (!repeat) return;
    if (yes) void addEntry(repeat);
    else void once(() => advance(repeat));
}

function browse() {
    browsing.value = true;
    return goTo(session.pages[0]?.node ?? 'end');
}

const toRequest = () =>
    once(() => {
        direction.value = 'back';
        browsing.value = false;
        atRequest.value = true;
    });

/** Enter goes on, as in any form; where questions share the screen it goes to the next field. */
function enter(e: KeyboardEvent) {
    const from = e.target as HTMLElement;
    if (e.isComposing || e.defaultPrevented || place.value !== 'page') return;
    if (!from.matches('input:not([type="search"], [type="file"])')) return;
    e.preventDefault();
    if (page.value?.kind === 'question') return void next();
    const all = focusable(root.value!).filter((el) => el.matches('input, select, textarea, button'));
    const here = all.indexOf(from);
    const group = (el: HTMLElement) =>
        el instanceof HTMLInputElement && el.type === 'radio' ? el.name : null;
    all.slice(here + 1)
        .find((el) => group(el) === null || group(el) !== group(from))
        ?.focus();
}

/** Leaving a question on a shared screen checks that question. */
function left(e: FocusEvent) {
    const now = page.value;
    if (!now || now.kind === 'question' || place.value !== 'page') return;
    const to = e.relatedTarget as HTMLElement | null;
    const question = fill.current.value;
    const element = question && document.getElementById(elementOf(question));
    if (!question || !element?.contains(e.target as Node) || (to && element.contains(to))) return;
    // Previous, the menu and dialogs do not ask for a check.
    if (to && !root.value?.contains(to)) return;
    fill.afterPress(() => fill.check(question));
}

const back = useBackButton(props.purpose !== 'preview' && !props.embedded, () => {
    if (place.value === 'finished') void leave();
    else if (!browsing.value && !atRequest.value) void toRequest();
    else if (atRequest.value) void saveAndLeave();
    else void previous();
});
const swipe = useSwipe(
    () => props.swipe && place.value === 'page',
    (to) => void (to === 'next' ? next() : session.isFirst || previous()),
);

// ---- Leaving and finishing ----

/** Loading the page again is good advice elsewhere, but here it would throw away what was not saved. */
const inWords = (e: unknown) => (hasWords(e) ? errorText(e) : t('save_failed_text'));
const saveProblem = computed(() => (save.failed.value === null ? null : inWords(save.failed.value)));

async function leave() {
    if (props.onSave && !record.value && !(await save.now())) return;
    gone = true;
    await back.release();
    emit('leave');
}

async function saveAndLeave() {
    if (!props.onSave && props.purpose !== 'preview' && session.summary.answered > 0 && !record.value) {
        const sure = await confirm({
            title: t('leave_ask'),
            text: t('leave_text'),
            confirm: t('leave_yes'),
            danger: true,
        });
        if (!sure) return;
    }
    await once(leave);
}

const discard = () =>
    leaveBehind(
        { title: t('discard_ask'), text: t('discard_text'), confirm: t('discard_yes') },
        props.onDiscard,
    );
const revert = () =>
    leaveBehind(
        {
            title: t('revert_ask'),
            text: t('revert_text', { time: formatTime(openedAt) }),
            confirm: t('revert_yes'),
        },
        props.onRevert,
    );

/** Leaves without keeping what is on the screen, when the person wants that and the work is done. */
async function leaveBehind(
    question: { title: string; text: string; confirm: string },
    work?: () => unknown,
): Promise<void> {
    const done = await confirm({
        ...question,
        danger: true,
        work: async () => {
            gone = true;
            try {
                // Saves nothing more, but waits for what is being saved.
                await save.now();
                await work?.();
            } catch (e) {
                // The form stays open after all, and so does whatever was not saved a moment ago.
                gone = false;
                save.soon();
                throw e;
            }
        },
    });
    if (!done) return;
    await back.release();
    emit('leave');
}

/** Nothing that is done from now on would be in the record. So the form takes no more, and says why. */
const finishing = ref(false);
const finishProblem = ref<string | null>(null);

async function finalise() {
    if (finishing.value) return;
    const pressed = document.activeElement;
    finishing.value = true;
    finishProblem.value = null;
    try {
        await fill.flush();
        const result = await session.finalise();
        if (!result.ok || fill.unread.size > 0) {
            for (const { question } of fill.problems()) fill.check(question);
            // The end of the form is where all problems are listed.
            atRequest.value = false;
            browsing.value = true;
            session.goTo('end');
            finishing.value = false;
            await nextTick();
            end.value?.focusProblems();
            return;
        }
        // A draft that is still being written must not arrive after the finished record.
        await save.now();
        ending = true;
        await props.onFinalise?.(result.record);
        record.value = result.record;
    } catch (e) {
        if (!(e instanceof DOMException && e.name === 'AbortError')) finishProblem.value = inWords(e);
        // Being inert has cost the button its focus, and as long as it is, it cannot get it back.
        finishing.value = false;
        void nextTick(() => pressed instanceof HTMLElement && pressed.focus());
    } finally {
        ending = false;
        finishing.value = false;
    }
}

const words = computed((): { finalise: FillKey; about: FillKey; done: FillKey; after: FillKey } => {
    if (props.correction) {
        return {
            finalise: 'save_correction',
            about: 'about_correction',
            done: 'done_correction',
            after: 'after_correction',
        };
    }
    const kinds = {
        collect: {
            finalise: 'finalise',
            about: 'about_finalise',
            done: 'done_collect',
            after: 'after_collect',
        },
        public: { finalise: 'send', about: 'about_send', done: 'done_public', after: 'after_public' },
        preview: { finalise: 'finish_test', about: 'about_test', done: 'done_test', after: 'after_test' },
        office: {
            finalise: 'save_correction',
            about: 'about_office',
            done: 'done_correction',
            after: 'after_office',
        },
    } as const;
    return kinds[props.purpose];
});
const canDraft = computed(
    () => props.onSave !== undefined && props.purpose === 'collect' && !props.correction,
);

// ---- The menu ----

const contents = ref(false);
const sheet = ref<'language' | 'looks' | 'help' | null>(null);
const clearable = computed(() => {
    const question = fill.current.value;
    if (place.value !== 'page' || !question || question.readonly) return null;
    return question.answered || fill.unread.has(question.id) ? question : null;
});
const savedLine = computed(() => {
    if (!props.onSave) return null;
    if (save.failed.value !== null) return t('saved_not');
    return save.savedAt.value === null
        ? t('saved_none')
        : t('saved', { time: formatTime(save.savedAt.value) });
});

/** Always the same lines in the same order; what does not apply is there but cannot be pressed. */
const menu = computed((): MenuItem[] => [
    { id: 'contents', label: t('contents'), icon: iconToc },
    {
        id: 'language',
        label: t('form_language'),
        icon: iconTranslate,
        disabled: languages.value.length < 2,
        note: languages.value.length < 2 ? t('one_language') : languageName(session.language),
    },
    { id: 'looks', label: t('looks'), icon: iconFormatSize },
    {
        id: 'contrast',
        label: common('high_visibility'),
        icon: iconContrast,
        note: t(scheme.value.endsWith('-hc') ? 'on' : 'off'),
    },
    {
        id: 'clear',
        label: t('clear_answer'),
        icon: iconBackspace,
        disabled: clearable.value === null,
        note: clearable.value === null ? t('nothing_to_clear') : undefined,
        divider: true,
    },
    { id: 'help', label: common('help'), icon: iconHelp },
    { id: 'leave', label: t(leaveLabel.value), icon: iconSave, divider: true },
    ...(props.onRevert
        ? [{ id: 'revert', label: t('revert'), icon: iconUndo, disabled: !altered.value }]
        : []),
    ...(props.onDiscard ? [{ id: 'discard', label: t('discard'), icon: iconDelete, danger: true }] : []),
    ...(savedLine.value ? [{ id: 'saved', label: savedLine.value, disabled: true, divider: true }] : []),
]);
const leaveLabel = computed((): FillKey => (props.onSave ? 'save_and_close' : 'close_form'));

async function choose(id: string) {
    if (id === 'contents') {
        await fill.flush();
        contents.value = true;
    } else if (id === 'language' || id === 'looks' || id === 'help') sheet.value = id;
    else if (id === 'contrast') setAppearance({ contrast: scheme.value.endsWith('-hc') ? 'normal' : 'high' });
    else if (id === 'clear' && clearable.value) fill.clear(clearable.value);
    else if (id === 'leave') await saveAndLeave();
    else if (id === 'discard') await discard();
    else if (id === 'revert') await revert();
}

function speak(name: string) {
    session.setLanguage(name);
    save.soon();
    sheet.value = null;
}

const showsProgress = computed(
    () => (props.progress ?? props.purpose === 'public') && place.value === 'page',
);
const isShared = computed(() => page.value?.kind === 'group' || page.value?.kind === 'form');
const pageLabel = computed(() => page.value?.node?.label);
/** Saves what is on the screen, also what is only half typed. False when that did not work. For a lock, for example. */
async function keep(): Promise<boolean> {
    await fill.flush();
    return save.now();
}
defineExpose({ goTo, finalise, saveAndLeave, keep });
</script>

<template>
    <FillFrame
        :embedded="embedded"
        :turned="fill.turned.value"
        @touchstart.passive="swipe.onTouchstart"
        @touchend.passive="swipe.onTouchend"
    >
        <template #bar>
            <AppBar
                :title="form.title"
                :note="note"
                :leave="place === 'finished' ? undefined : 'close'"
                :leave-label="t(leaveLabel)"
                @leave="saveAndLeave"
            >
                <template v-if="place !== 'finished'" #actions>
                    <Menu :items="menu" :label="common('more_options')" @choose="choose">
                        <template #trigger="{ props: trigger }">
                            <IconButton
                                v-bind="trigger"
                                :disabled="finishing"
                                :icon="iconMoreVert"
                                :label="common('more_options')"
                            />
                        </template>
                    </Menu>
                </template>
                <template v-if="showsProgress" #status>
                    <ProgressBar
                        hide-label
                        :label="t('progress')"
                        :value="session.progress"
                        :amount="formatPercent(session.progress)"
                    />
                </template>
            </AppBar>
        </template>

        <div ref="root" class="fill" @keydown.enter="enter" @focusout="left">
            <Banner v-if="saveProblem" tone="error" :heading="t('save_failed')">
                {{ saveProblem }}
                <template #actions>
                    <Button kind="text" @click="save.now()">{{ common('try_again') }}</Button>
                </template>
            </Banner>
            <Banner v-if="form.recordAudio && place === 'page' && session.isFirst" tone="warning">
                {{ t('no_background_sound') }}
            </Banner>

            <div :key="placeId" :class="['fill-page', `fill-page-${direction}`]" :inert="finishing">
                <template v-if="place === 'page' && page">
                    <div v-if="position || around.length" class="fill-position ui-caption ui-muted">
                        <p v-if="position">{{ position }}</p>
                        <p v-if="around.length" v-bind="speech">{{ around.join(' › ') }}</p>
                    </div>
                    <ErrorSummary v-if="refused && isShared" ref="summary" :problems="pageProblems">
                        <template #problem="{ text, fault }"
                            ><FaultLine :name="text" :fault="fault"
                        /></template>
                    </ErrorSummary>
                    <template v-if="page.kind === 'question'">
                        <QuestionBox
                            v-for="node in page.nodes as readonly Question[]"
                            :key="node.id"
                            alone
                            :node="node"
                        />
                    </template>
                    <RepeatOverview
                        v-else-if="page.kind === 'repeat'"
                        :repeat="page.node as Repeat"
                        @open="openEntry"
                        @add="addEntry(page.node as Repeat)"
                    />
                    <template v-else>
                        <h2
                            :class="[
                                'fill-label fill-overview-title fill-title',
                                { 'ui-visually-hidden': !pageLabel?.plain },
                            ]"
                            tabindex="-1"
                            data-fill-focus
                            v-bind="speech"
                            :dir="fill.dirOf({ label: pageLabel ?? null })"
                        >
                            <FormText v-if="pageLabel?.plain" :text="pageLabel" />
                            <template v-else>{{
                                page.node?.kind === 'instance'
                                    ? entryTitle(page.node)
                                    : t('questions_together')
                            }}</template>
                        </h2>
                        <MediaBlock
                            v-if="page.node?.kind === 'group'"
                            :media="page.node.media"
                            :about="pageLabel?.plain ?? ''"
                        />
                        <NodeList :nodes="page.nodes" />
                    </template>
                </template>

                <EndOfForm
                    v-else-if="place === 'end'"
                    ref="end"
                    :words="{ ...words, draft: canDraft ? 'about_draft' : null }"
                    @go="goTo($event, true)"
                />

                <RequestPage
                    v-else-if="place === 'request' && correction"
                    :note="correction.note"
                    :by="correction.by"
                    :questions="asked"
                    :before="before"
                    @go="goTo($event)"
                    @all="browse"
                />

                <slot v-else-if="record" name="finished" :record="record">
                    <div class="fill-finished">
                        <Icon class="fill-finished-mark" :icon="iconCheckCircle" size="l" />
                        <h2 class="fill-label fill-overview-title" tabindex="-1" data-fill-focus>
                            {{ t(words.done) }}
                        </h2>
                        <p v-if="record.instanceName">
                            <strong>{{ record.instanceName }}</strong>
                        </p>
                        <p class="ui-muted">{{ t(words.after) }}</p>
                    </div>
                </slot>
            </div>
            <Banner v-if="finishing" class="fill-finishing">{{ t('finishing') }}</Banner>
            <Banner v-if="finishProblem" tone="error" :heading="t('finish_failed')">{{
                finishProblem
            }}</Banner>
        </div>

        <!-- Each list asks with a dialog of its own: after the last animal comes the question about the next person. -->
        <Dialog
            v-if="adding"
            :key="adding.id"
            open
            size="s"
            :title="t('add_another', { label: entryName(adding) })"
            @update:open="answerAdding(false)"
        >
            <p class="ui-muted">{{ t('added_so_far', { n: adding.instances.length }) }}</p>
            <template #actions>
                <Button kind="text" @click="answerAdding(false)">{{ t('add_no') }}</Button>
                <Button kind="filled" @click="answerAdding(true)">{{ common('add') }}</Button>
            </template>
        </Dialog>
        <ContentsSheet v-if="contents" v-model:open="contents" @go="goTo($event)" />
        <MenuSheets v-model="sheet" @language="speak"
            ><template #help><slot name="help" /></template
        ></MenuSheets>

        <template #foot>
            <ActionBar :inert="finishing">
                <template v-if="place === 'finished'">
                    <Button kind="filled" @click="saveAndLeave">{{ common('close') }}</Button>
                </template>
                <template v-else-if="!browsing">
                    <Button v-if="!atRequest" @click="toRequest">{{ t('request_back') }}</Button>
                    <Button kind="filled" :busy="finishing" :icon="iconCheck" @click="finalise">{{
                        t('save_correction')
                    }}</Button>
                </template>
                <template v-else-if="place === 'end'">
                    <Button v-if="canDraft" kind="tonal" @click="saveAndLeave">{{ t('save_draft') }}</Button>
                    <Button v-else-if="session.pages.length" :icon="iconArrowBack" @click="previous">{{
                        common('previous')
                    }}</Button>
                    <Button kind="filled" :busy="finishing" @click="finalise">{{ t(words.finalise) }}</Button>
                </template>
                <template v-else>
                    <Button v-if="!session.isFirst || correction" :icon="iconArrowBack" @click="previous">{{
                        common('previous')
                    }}</Button>
                    <Button kind="filled" :trailing="iconArrowForward" @click="next">{{
                        common('next')
                    }}</Button>
                </template>
            </ActionBar>
        </template>
    </FillFrame>
</template>

<style>
.fill,
.fill-page {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-16);
}

.fill-page {
    animation: fill-arrive var(--kds-motion-effects-default) ease-out;
}

.fill-page-back {
    --fill-shift: -1;
}

[dir='rtl'] .fill-page-forward {
    --fill-shift: -1;
}

[dir='rtl'] .fill-page-back {
    --fill-shift: 1;
}

@keyframes fill-arrive {
    from {
        opacity: 0;
        transform: translateX(calc(var(--kds-motion-question-shift, 0px) * var(--fill-shift, 1)));
    }
}

@media (prefers-reduced-motion: reduce) {
    .fill-page {
        animation: none;
    }
}

.fill-position {
    display: grid;
    gap: 2px;
}

.fill-wide {
    flex-basis: 100%;
}

/* Most records are finished at once, and then there is nothing to read. */
.fill-finishing {
    animation: ui-appear var(--kds-motion-effects-default) linear 0.7s both;
}

.fill-finished {
    display: grid;
    justify-items: center;
    gap: var(--kds-space-12);
    padding-block: var(--kds-space-32);
    text-align: center;
}

.fill-finished-mark {
    color: var(--kds-color-success);
}
</style>
