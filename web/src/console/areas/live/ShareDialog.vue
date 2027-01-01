<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { call } from '@/lib/api/client';
import type { LiveInteraction, LiveShare } from '@/lib/api/types.gen';
import { errorText, formatDate, formatDateTime } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import CodeText from '@/ui/CodeText.vue';
import Dialog from '@/ui/Dialog.vue';
import { confirm } from '@/ui/dialogs';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import { moveFocusTo } from '@/ui/use/focus';
import { kindName } from '@/polls/kinds';
import { useAttempt, useSubmit } from '../../form';
import { person } from '../../session';
import { useSession } from './session';
import { h } from './words';

// Links with which others read the results, until they end or a host ends them.
const props = defineProps<{ polls: readonly LiveInteraction[] }>();
const open = defineModel<boolean>('open', { required: true });
const session = useSession();
const path = { session: session.id };

const shares = ref<LiveShare[]>([]);
const failed = ref('');
const which = ref('all');
const chosen = ref<string[]>([]);
const days = ref(7);
/** The link that was just made, and which one it is. */
const link = ref('');
const made = ref('');
const copy = ref<HTMLElement>();

async function look() {
    failed.value = '';
    try {
        await list();
    } catch (e) {
        failed.value = errorText(e);
    }
}
async function list() {
    shares.value = (await call('GET /api/v1/live/{session}/shares', { path })).shares;
}
watch(open, (now) => {
    if (!now) return;
    which.value = 'all';
    chosen.value = [];
    days.value = 7;
    link.value = '';
    form.clear();
    void look();
});
const choose = (id: string, on: boolean) =>
    (chosen.value = on ? [...chosen.value, id] : chosen.value.filter((x) => x !== id));
const some = computed(() => which.value === 'some');
const ways = [
    { value: 'all', label: h('pass_on_all'), hint: h('pass_on_all_hint') },
    { value: 'some', label: h('pass_on_some') },
];
/** In days. */
const times = [1, 7, 30, 90].map((n) => ({ value: n, label: h('pass_on_day', { n }) }));

const attempt = useAttempt(() => shares.value, { open: () => open.value, read: look });
const form = useSubmit(
    ['days', 'polls'],
    async () => {
        const { share, secret } = await call('POST /api/v1/live/{session}/shares', {
            path,
            body: { polls: some.value ? chosen.value : [], days: days.value },
            attempt,
        }).catch((e: unknown) => {
            // It may be there all the same. That the list cannot be fetched either is no news then.
            void list().catch(() => {});
            throw e;
        });
        shares.value = [share, ...shares.value.filter((s) => s.id !== share.id)];
        made.value = share.id;
        link.value = `${person().site.url}/live/results/#${secret}`;
        // To be heard, because it is said only now; the button to copy it comes next.
        void moveFocusTo(() => copy.value);
    },
    () => ({ polls: some.value && !chosen.value.length ? h('pass_on_one') : undefined }),
    attempt,
);

/** Which results somebody reads with a link. */
function what(share: LiveShare): string {
    if (!share.polls.length) return h('pass_on_line_all');
    const titles = session.room.interactions.filter((p) => share.polls.includes(p.id)).map((p) => p.title);
    return titles.length > 2
        ? h('pass_on_line_some', { title: titles[0]!, n: titles.length - 1 })
        : titles.join(' · ') || h('pass_on_line_gone');
}
const facts = (share: LiveShare) => ({
    date: formatDate(share.ends_at),
    time: formatDateTime(share.created_at),
});

async function end(share: LiveShare) {
    const yes = await confirm({
        title: h('pass_on_end_sure'),
        text: h('pass_on_end_text'),
        confirm: h('pass_on_end'),
        danger: true,
    });
    if (!yes) return;
    failed.value = '';
    try {
        await call('DELETE /api/v1/live/{session}/shares/{share}', { path: { ...path, share: share.id } });
        shares.value = shares.value.filter((s) => s.id !== share.id);
        if (share.id === made.value) link.value = '';
        showSnack(h('pass_on_ended'));
    } catch (e) {
        await look();
        failed.value = errorText(e);
    }
}
</script>

<template>
    <Dialog v-model:open="open" :title="h('pass_on')">
        <div class="ui-stack">
            <div v-if="link" class="ui-stack-s">
                <p ref="copy" tabindex="-1">{{ h('pass_on_done') }}</p>
                <CodeText :text="link" :label="h('pass_on_link')" />
            </div>
            <form v-else id="pass-on" class="ui-stack" novalidate @submit.prevent="form.submit">
                <p>{{ h('pass_on_text') }}</p>
                <p class="ui-muted">{{ h('pass_on_kept') }}</p>
                <RadioGroup v-model="which" :label="h('pass_on_which')" :options="ways" />
                <fieldset v-if="some" class="ui-stack-s">
                    <legend class="ui-visually-hidden">{{ h('pass_on_which') }}</legend>
                    <Checkbox
                        v-for="(p, i) in props.polls"
                        :key="p.id"
                        :label="p.title"
                        :hint="kindName(p.kind)"
                        :error="i ? undefined : form.errors['polls']"
                        :model-value="chosen.includes(p.id)"
                        @update:model-value="choose(p.id, $event)"
                    />
                </fieldset>
                <Select
                    v-model="days"
                    :label="h('pass_on_days')"
                    :options="times"
                    :error="form.errors['days']"
                />
                <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            </form>
            <Banner v-if="failed" tone="error">{{ failed }}</Banner>
            <section v-if="shares.length" class="ui-stack-s">
                <h3 class="ui-label">{{ h('pass_on_have') }}</h3>
                <ul class="h-shares">
                    <li v-for="s in shares" :key="s.id">
                        <div>
                            <p>{{ what(s) }}</p>
                            <p class="ui-caption ui-muted">{{ h('pass_on_line', facts(s)) }}</p>
                        </div>
                        <Button
                            kind="danger-text"
                            :aria-label="h('pass_on_end_this', { what: what(s), ...facts(s) })"
                            @click="end(s)"
                            >{{ h('pass_on_end') }}</Button
                        >
                    </li>
                </ul>
            </section>
        </div>
        <template v-if="!link" #actions>
            <Button kind="filled" type="submit" form="pass-on" :busy="form.busy">{{
                h('pass_on_make')
            }}</Button>
        </template>
    </Dialog>
</template>

<style>
.h-shares > li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-16);
    padding-block: var(--kds-space-8);
}

.h-shares > li > div {
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.h-shares > li + li {
    border-block-start: 1px solid var(--kds-color-divider);
}
</style>
