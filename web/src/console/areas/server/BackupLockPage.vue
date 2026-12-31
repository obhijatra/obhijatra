<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, ref, shallowRef, useTemplateRef } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import type { BackupCode } from '@/lib/api/types.gen';
import { common, formatDateTime, toLatinDigits, toLocalDigits } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import { iconDownload, iconPrint } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import { useSubmit, useUnsaved } from '../../form';
import { saveAs } from '../../save';
import { siteName } from '../../session';
import { t } from '../../words';
import { zoneHere } from './backups';
import { s } from './words';

// Chooses what opens the backups. A code is shown once, and the server uses it only after the person has
// shown that it was written down: a code that nobody has would make every backup worthless.
const router = useRouter();
const backups = useAsync((signal) => call('GET /api/v1/backups', { signal }));
const how = ref<'code' | 'key'>('code');
const made = shallowRef<BackupCode>();
const typed = ref('');
const key = ref('');
const heading = useTemplateRef<HTMLElement>('heading');
useUnsaved(() => made.value !== undefined);

/** As the server reads a code: it holds no O, I or L, so these are a 0 and a 1 in somebody's handwriting. */
const letters = (text: string) =>
    toLatinDigits(text)
        .toUpperCase()
        .replace(/[^A-Z0-9]/g, '')
        .replace(/O/g, '0')
        .replace(/[IL]/g, '1');

const make = useSubmit([], async () => {
    made.value = await call('POST /api/v1/backups/code', {});
    await nextTick();
    heading.value?.focus();
});
const use = useSubmit(
    ['end'],
    async (attempt) => {
        await call('POST /api/v1/backups/code/kept', { body: { since: made.value!.since }, attempt });
        made.value = undefined;
        await done();
    },
    () => ({
        end: letters(made.value!.code).endsWith(letters(typed.value).padStart(4, ' '))
            ? undefined
            : s('code_check_wrong'),
    }),
);
const own = useSubmit(
    ['key'],
    async (attempt) => {
        await call('POST /api/v1/backups/key', { body: { key: key.value.replace(/\s+/g, '') }, attempt });
        await done();
    },
    () => {
        // It must not even leave this page.
        if (/AGE-SECRET-KEY/i.test(key.value)) {
            key.value = '';
            return { key: s('key_secret') };
        }
        return { key: key.value.trim() ? undefined : s('key_empty') };
    },
);

async function done() {
    const again = !!backups.data?.lock;
    // It has begun, unless there is no room, or another one was being made at that moment.
    const now = await call('GET /api/v1/backups', {}).catch(() => undefined);
    await router.push('/server/backups');
    showSnack(now?.doing ? s(again ? 'locked_new' : 'locked') : t('saved'));
}
function save() {
    const text = [about(), '', made.value!.code, '', s('code_ready_text'), s('code_keep'), ''].join('\n');
    saveAs(new Blob([text], { type: 'text/plain' }), 'obhijatra-backup-code.txt');
}
const print = () => window.print();
/** Whoever puts a backup back is asked for the code of that very moment, by the clock of the server. */
function about(): string {
    const { since } = made.value!;
    const zone = toLocalDigits(zoneHere(since));
    return s('code_file', { site: siteName.value, when: formatDateTime(since), zone });
}
</script>

<template>
    <PageHeader
        :title="s('with')"
        :note="s(backups.data?.lock ? 'code_new_about' : 'code_about')"
        :above="[
            { label: t('server'), to: '/server' },
            { label: s('backups'), to: '/server/backups' },
        ]"
    />
    <AsyncView v-slot="{ data }" :of="backups" :lines="4">
        <p v-if="!data.may_lock">{{ s('opens_ask') }}</p>
        <form v-else-if="made" class="c-form ui-stack-l" novalidate @submit.prevent="use.submit">
            <div class="ui-stack">
                <h2 ref="heading" class="ui-title" tabindex="-1">{{ s('code_ready') }}</h2>
                <p>{{ s('code_ready_text') }}</p>
                <CodeText :text="made.code" :label="s('code')" large />
                <p class="ui-caption c-only-print">{{ about() }}</p>
                <p>{{ s('code_keep') }}</p>
                <div class="ui-cluster ui-no-print">
                    <Button :icon="iconPrint" @click="print">{{ common('print') }}</Button>
                    <Button :icon="iconDownload" @click="save">{{ s('code_save') }}</Button>
                </div>
            </div>
            <div class="ui-no-print">
                <TextField
                    v-model="typed"
                    code
                    width="s"
                    autocomplete="off"
                    autocapitalize="characters"
                    spellcheck="false"
                    maxlength="8"
                    :label="s('code_check')"
                    :hint="s('code_check_hint')"
                    :error="use.errors['end']"
                />
            </div>
            <Banner v-if="use.failure" tone="error">{{ use.failure }}</Banner>
            <div class="c-form-actions ui-no-print">
                <Button kind="filled" type="submit" :busy="use.busy">{{ s('code_use') }}</Button>
            </div>
        </form>
        <form
            v-else
            class="c-form ui-stack-l"
            novalidate
            @submit.prevent="how === 'code' ? make.submit($event) : own.submit($event)"
        >
            <RadioGroup
                v-model="how"
                :label="s('with')"
                hide-label
                :options="[
                    { value: 'code', label: s('with_code'), hint: s('with_code_hint') },
                    { value: 'key', label: s('with_key'), hint: s('with_key_hint') },
                ]"
            />
            <TextArea
                v-if="how === 'key'"
                v-model="key"
                spellcheck="false"
                autocomplete="off"
                :label="s('key')"
                :hint="s('key_hint')"
                :error="own.errors['key']"
            />
            <Banner v-if="make.failure ?? own.failure" tone="error">{{ make.failure ?? own.failure }}</Banner>
            <div class="c-form-actions">
                <Button kind="filled" type="submit" :busy="make.busy || own.busy">{{
                    s(how === 'code' ? 'code_make' : 'key_use')
                }}</Button>
                <Button kind="text" :to="data.lock ? '/server/backups' : '/server'">{{
                    common('cancel')
                }}</Button>
            </div>
        </form>
    </AsyncView>
</template>

<style>
.c-only-print {
    display: none;
}

@media print {
    .c-only-print {
        display: block;
    }
}
</style>
