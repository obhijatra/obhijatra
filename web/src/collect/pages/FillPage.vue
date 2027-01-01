<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, useTemplateRef } from 'vue';
import type { Draft, Finished } from '@/engine/types';
import { OpenForm, type OpenedForm } from '@/fill';
import { whereNow } from '@/fill/controls/whereabouts';
import { common, errorText } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import AppBar from '@/ui/AppBar.vue';
import EmptyState from '@/ui/EmptyState.vue';
import Icon from '@/ui/Icon.vue';
import Spinner from '@/ui/Spinner.vue';
import { iconAdd, iconCheckCircle, iconDoNotDisturbOn, iconError } from '@/ui/icons/icons';
import { router } from '../router';
import type { About } from '../state/about';
import { engine, sync } from '../state/app';
import { Filling, type Task, type Unoffered, draftOf, rememberDraft } from '../state/filling';
import { standing } from '../state/progress';
import { policy, swipe } from '../state/settings';
import { holdVersion } from '../state/update';
import { t } from '../words';

// Filling in a form: a new record, a draft, or the correction of a finished record. The form screens
// draw everything; this page gives them the form and puts the answers into the store.
const props = defineProps<{
    form?: string | undefined;
    /** An entry of a list with which a new record begins. */
    about?: About | undefined;
    draft?: string | undefined;
    corrects?: string | undefined;
}>();

const mine = engine.value!;
const { currentRoute } = router;
let address = currentRoute.value.fullPath;
let { about } = props;
const filling = shallowRef<Filling | null>(null);
const problem = shallowRef<unknown>(null);
/** Why the form was not begun with the entry. */
const unoffered = shallowRef<Unoffered | null>(null);
/** Goes up for every record that is begun on this page. */
const round = ref(0);
const opener = useTemplateRef<{ keep(): Promise<boolean>; close(): Promise<void> }>('opener');

let gone = false;
let letVersionGo = () => {};
// A form left open for days must not be cut off by an update.
void holdVersion().then((letGo) => (gone ? letGo() : (letVersionGo = letGo)));

async function open(): Promise<void> {
    problem.value = null;
    try {
        const kept = await draftOf(mine, address);
        const task: Task = kept
            ? { draft: kept }
            : props.draft !== undefined
              ? { draft: props.draft }
              : props.corrects !== undefined
                ? { corrects: props.corrects }
                : { form: props.form!, about };
        const next = await Filling.open(mine, task);
        if (gone) next.letGo();
        else filling.value = next;
    } catch (e) {
        problem.value = e;
    }
}
void open();

const undo = mine.vault.beforeLock(async () => {
    await opener.value?.keep();
});
onBeforeUnmount(() => {
    gone = true;
    undo();
    filling.value?.letGo();
    letVersionGo();
});

const options = computed(() => {
    const it = filling.value;
    return it && { ...it.plan.options, location: () => whereNow().catch(() => null) };
});
/** What stands under the form's name: which record this is, and who can read it. */
const note = computed(() => {
    const { record, original, title, sealed } = filling.value?.plan ?? {};
    const parts = [(record || original) && title, sealed && t('form_e2ee')];
    return parts.filter(Boolean).join(' · ') || undefined;
});
const correction = computed(() => {
    const note = filling.value?.plan.original?.note;
    return note ? { note } : undefined;
});

async function save(it: Filling, draft: Draft): Promise<void> {
    await it.save(draft);
    if (it.plan.record) rememberDraft(address, it.plan.record);
}

/** Where somebody goes on who wanted to begin with an entry: there, or to its list if it is not there any more. */
const backTo = computed(() => {
    if (!props.about) return '/';
    const list = `/lists/${props.about.list}`;
    return unoffered.value?.entry === null ? list : `${list}/${encodeURIComponent(props.about.row)}`;
});
const whyNot = computed(() => {
    if (!unoffered.value || !filling.value) return '';
    const { question, entry } = unoffered.value;
    const form = filling.value.plan.title;
    if (entry === null) return t('unoffered_missing');
    return question
        ? t('unoffered_text', { form, question, entry: entry || t('entry') })
        : t('unoffered_gone', { form });
});
const line = computed(() => (sync.value ? standing(sync.value) : null));
const finished = async (it: Filling, record: Finished): Promise<void> => {
    await it.finalise(record);
    rememberDraft(address, '');
};
async function discard(it: Filling): Promise<void> {
    await it.discard();
    rememberDraft(address, '');
}

async function revert(it: Filling): Promise<void> {
    await it.revert();
    rememberDraft(address, '');
}

/** The form was read, and nothing of it has been shown yet. */
function opened(it: Filling, form: OpenedForm): void {
    unoffered.value = it.opened(form);
    if (unoffered.value) it.letGo();
}

/** Begins a record of this form, without an entry. */
async function begin(form: string): Promise<void> {
    filling.value = null;
    unoffered.value = null;
    about = undefined;
    round.value++;
    const { path } = currentRoute.value;
    await router.replace(`/fill/new/${form}`);
    // At another path it is another page, which opens the form itself.
    if (gone || currentRoute.value.path !== path) return;
    address = currentRoute.value.fullPath;
    await open();
}

/** The same form once more, without a way through the list of forms. */
let again = false;
function another(): void {
    again = true;
    void opener.value?.close();
}

function leave(): void {
    const it = filling.value;
    it?.letGo();
    rememberDraft(address, '');
    if (again && it) {
        again = false;
        void begin(it.plan.form);
        return;
    }
    const { back, fill } = (history.state ?? {}) as { back?: string | null; fill?: boolean };
    // After the page was loaded again, the step before may still be this page.
    if (back && !fill && back !== address) router.back();
    else void router.replace('/');
}
</script>

<template>
    <OpenForm
        v-if="filling && options && !unoffered"
        ref="opener"
        :key="round"
        :source="filling.plan.source"
        :options="options"
        :note="note"
        :correction="correction"
        :max-file-bytes="policy?.max_file_bytes"
        :swipe="swipe"
        :on-save="(d: Draft) => save(filling!, d)"
        :on-finalise="(r: Finished) => finished(filling!, r)"
        :on-discard="() => discard(filling!)"
        :on-revert="filling.plan.before && (() => revert(filling!))"
        @opened="(form: OpenedForm) => opened(filling!, form)"
        @leave="leave"
    >
        <template #finished="{ record }">
            <div class="a-finished">
                <Icon class="a-finished-mark" :icon="iconCheckCircle" size="l" />
                <h2 class="ui-headline-s" tabindex="-1" data-fill-focus>
                    {{ t(filling.plan.original ? 'finished_correction' : 'finished') }}
                </h2>
                <p v-if="record.instanceName">
                    <strong>{{ record.instanceName }}</strong>
                </p>
                <p>
                    {{
                        t(
                            filling.plan.byHand
                                ? 'finished_by_hand'
                                : line?.state === 'offline'
                                  ? 'finished_offline'
                                  : 'finished_text',
                        )
                    }}
                </p>
                <Button v-if="!filling.plan.original" :icon="iconAdd" @click="another">{{
                    t('fill_another')
                }}</Button>
            </div>
        </template>
        <template #help>
            <p>{{ t('help_drafts') }}</p>
        </template>
    </OpenForm>
    <CollectLayout v-else-if="unoffered && filling">
        <template #bar><AppBar :title="filling.plan.title" leave="back" :leave-to="backTo" /></template>
        <EmptyState :icon="iconDoNotDisturbOn" :heading="t('unoffered')" role="alert">
            {{ whyNot }}
            <template #actions>
                <Button kind="tonal" :to="backTo">{{
                    t(unoffered.entry === null ? 'unoffered_to_list' : 'unoffered_back')
                }}</Button>
                <Button @click="begin(filling.plan.form)">{{ t('unoffered_without') }}</Button>
            </template>
        </EmptyState>
    </CollectLayout>
    <CollectLayout v-else-if="problem">
        <template #bar><AppBar :title="t('filling')" leave="back" leave-to="/" /></template>
        <EmptyState :icon="iconError" :heading="t('fill_failed')" role="alert">
            {{ errorText(problem) }}
            <template #actions>
                <Button kind="tonal" @click="open">{{ common('try_again') }}</Button>
                <Button to="/">{{ t('to_forms') }}</Button>
            </template>
        </EmptyState>
    </CollectLayout>
    <div v-else class="a-starting" role="status">
        <Spinner /><span>{{ common('loading') }}</span>
    </div>
</template>

<style>
.a-finished {
    display: grid;
    justify-items: center;
    gap: var(--kds-space-12);
    padding-block: var(--kds-space-32);
    text-align: center;
}

.a-finished-mark {
    color: var(--kds-color-success);
}
</style>
