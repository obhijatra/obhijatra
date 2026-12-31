<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue';
import { useRouter } from 'vue-router';
import { formatRelative } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { showSnack } from '@/ui/snackbar';
import { me } from '../../session';
import { useProject } from '../../project';
import { useForm } from '../forms/form';
import { problemText } from '../forms/problems';
import { useDownload } from './download';
import { type Differences, isSame } from './model/differences';
import { someOf } from './problemWords';
import { useSession } from './session';
import { oneLine } from './titles';
import { s } from './words';

// Somebody else has saved the form meanwhile. It opens by itself; the page only has to hold it.
const session = useSession();
const context = useForm();
const project = useProject();
const router = useRouter();

const theirs = computed(() => session.theirs);
/** The same person in another window or on another computer. */
const own = computed(() => !!theirs.value && theirs.value.person.id === me.value?.id);
const name = computed(() => theirs.value?.person.name || s('theirs_somebody'));
const title = computed(() => {
    const what = theirs.value?.what ?? 'saved';
    return what === 'discarded'
        ? s('theirs_discarded')
        : s(own.value ? `theirs_${what}_own` : `theirs_${what}`, { name: name.value });
});
const when = computed(() => {
    const { at = 0, what } = theirs.value ?? {};
    if (!at) return '';
    return s(what === 'published' ? 'theirs_when_published' : 'theirs_when', { when: formatRelative(at) });
});

function linesOf(d: Differences): string[] {
    const names = (all: readonly string[]) => ({ names: someOf(all.map(oneLine)) });
    return [
        d.added.length && s('added', names(d.added)),
        d.removed.length && s('removed', names(d.removed)),
        d.changed.length && s('changed', names(d.changed)),
        d.order && s('changed_order'),
        d.lists.length && s('changed_lists', names(d.lists)),
        d.settings && s('changed_settings'),
        isSame(d) && s('no_difference'),
    ].filter((line) => typeof line === 'string');
}
// Both compare whole forms, so they are worked out only while somebody looks at them.
const sides = computed(() => {
    const all = theirs.value;
    if (!all || !session.deciding) return [];
    const { changed, mine } = all;
    const heading =
        all.what === 'discarded'
            ? s('theirs_changes_discarded')
            : s(own.value ? 'theirs_changes_own' : 'theirs_changes', { name: name.value });
    return [
        { heading, lines: changed ? linesOf(changed) : [s('theirs_xform')] },
        { heading: s('mine_changes'), lines: linesOf(mine) },
    ];
});

const busy = ref<'' | 'copy' | 'take'>('');
/** Whoever has gone elsewhere meanwhile stays there. */
let gone = false;
onBeforeUnmount(() => (gone = true));
const failure = shallowRef('');
const { download, downloading } = useDownload();

async function go(what: 'copy' | 'take', work: () => Promise<unknown>) {
    if (busy.value) return;
    busy.value = what;
    failure.value = '';
    try {
        await work();
    } catch (e) {
        failure.value = problemText(e);
    }
    busy.value = '';
}
const copy = () =>
    go('copy', async () => {
        const made = await session.keepAsCopy();
        session.deciding = false;
        void project.reload();
        if (!gone) await router.push(project.at('forms', made.id, 'build'));
        showSnack(s('copied', { name: made.name }));
    });
const take = () =>
    go('take', async () => {
        const shown = await session.takeTheirs();
        session.deciding = false;
        if (shown) return showSnack(s('taken'));
        await context.reload();
        if (!gone) await router.push(context.at('draft'));
    });
</script>

<template>
    <Dialog v-model:open="session.deciding" :title="title" size="m">
        <div class="ui-stack-l conflict">
            <p>{{ [when, s('theirs_text')].filter(Boolean).join(' ') }}</p>
            <div class="conflict-sides">
                <section v-for="{ heading, lines } in sides" :key="heading">
                    <h3 class="ui-label">{{ heading }}</h3>
                    <ul>
                        <li v-for="line in lines" :key="line">{{ line }}</li>
                    </ul>
                </section>
            </div>
            <Banner v-if="failure" tone="error">{{ failure }}</Banner>
            <div class="conflict-ways">
                <div>
                    <Button kind="filled" :busy="busy === 'copy'" :disabled="busy === 'take'" @click="copy">
                        {{ s('keep_copy') }}
                    </Button>
                    <p class="ui-muted">{{ s(own ? 'keep_copy_text_own' : 'keep_copy_text') }}</p>
                </div>
                <div>
                    <Button :busy="busy === 'take'" :disabled="busy === 'copy'" @click="take">
                        {{ s(own ? 'take_theirs_own' : 'take_theirs') }}
                    </Button>
                    <p class="ui-muted">{{ s('take_theirs_text') }}</p>
                </div>
            </div>
            <!-- Not at the foot of the dialog: on a phone that would hide the second way. -->
            <div class="conflict-more">
                <Button kind="text" :busy="downloading" @click="download">{{ s('excel_mine') }}</Button>
                <Button kind="text" @click="session.deciding = false">{{ s('later') }}</Button>
            </div>
        </div>
    </Dialog>
</template>

<style>
.conflict-sides {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 14rem), 1fr));
    gap: var(--kds-space-16);
}

.conflict-sides > section {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
    padding: var(--kds-space-12) var(--kds-space-16);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-m);
    overflow-wrap: anywhere;
}

.conflict-sides ul {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-4);
    padding-inline-start: 1.25rem;
    list-style: disc;
}

.conflict-ways {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-16);
}

.conflict-ways > div {
    display: grid;
    grid-template-columns: minmax(0, 15rem) minmax(0, 1fr);
    align-items: center;
    gap: var(--kds-space-8) var(--kds-space-16);
}

.conflict-more {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: var(--kds-space-8);
}

@media (max-width: 36em) {
    .conflict-ways > div {
        grid-template-columns: minmax(0, 1fr);
    }
}
</style>
