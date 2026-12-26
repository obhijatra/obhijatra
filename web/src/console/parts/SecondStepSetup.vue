<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import { call } from '@/lib/api/client';
import { common, toLatinDigits } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import CodeText from '@/ui/CodeText.vue';
import { iconContentCopy, iconDownload, iconPrint } from '@/ui/icons/icons';
import QrCode from '@/ui/QrCode.vue';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import { moveFocusTo } from '@/ui/use/focus';
import { useSubmit } from '../form';
import { person } from '../session';
import { t } from '../words';

// Adds an authenticator app: scan, prove that it works, keep the recovery codes. The codes are shown
// once, so the last step waits until the person says that they have them.
const emit = defineEmits<{ done: [] }>();

const who = person();
const secret = useAsync(() => call('POST /api/v1/me/second-step', {}));
const code = ref('');
const codes = ref<string[]>([]);
const kept = ref(false);
const reminder = ref(false);
const copied = ref(false);
const last = useTemplateRef<HTMLElement>('last');

const form = useSubmit(
    ['code'],
    async (attempt) => {
        const out = await call('POST /api/v1/me/second-step/confirm', {
            body: { code: toLatinDigits(code.value) },
            attempt,
        });
        codes.value = out.codes;
        void moveFocusTo(() => last.value);
    },
    () => ({ code: code.value.trim() ? undefined : t('code_empty') }),
);

const asText = computed(() =>
    [t('recovery_file', { site: who.site.name, email: who.email }), '', ...codes.value, ''].join('\n'),
);

async function copy() {
    try {
        await navigator.clipboard.writeText(asText.value);
        copied.value = true;
    } catch {
        // Not allowed here; the codes can still be saved, printed or written down.
    }
}

function save() {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([asText.value], { type: 'text/plain' }));
    a.download = 'obhijatra-recovery-codes.txt';
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
}

const print = () => window.print();

function finish() {
    reminder.value = !kept.value;
    if (kept.value) emit('done');
}
</script>

<template>
    <div v-if="codes.length" class="ui-stack">
        <Banner tone="success" :heading="t('second_step_on')">{{ t('recovery_text') }}</Banner>
        <h2 ref="last" class="ui-title-s" tabindex="-1">{{ t('recovery_codes') }}</h2>
        <ul class="c-codes" lang="en" translate="no">
            <li v-for="c in codes" :key="c">
                <code>{{ c }}</code>
            </li>
        </ul>
        <div class="ui-cluster ui-no-print">
            <Button :icon="iconDownload" @click="save">{{ t('recovery_save') }}</Button>
            <Button :icon="iconPrint" @click="print">{{ common('print') }}</Button>
            <Button :icon="iconContentCopy" @click="copy">{{ common(copied ? 'copied' : 'copy') }}</Button>
        </div>
        <Checkbox
            v-model="kept"
            class="ui-no-print"
            :label="t('recovery_kept')"
            :error="reminder && !kept ? t('recovery_kept_first') : undefined"
        />
        <div class="ui-no-print">
            <Button kind="filled" @click="finish">{{ common('done') }}</Button>
        </div>
    </div>
    <AsyncView v-else v-slot="{ data }" :of="secret">
        <ol class="c-steps">
            <li>
                <p class="ui-strong">{{ t('totp_app') }}</p>
                <p class="ui-muted">{{ t('totp_app_text') }}</p>
            </li>
            <li>
                <p class="ui-strong">{{ t('totp_scan') }}</p>
                <div class="c-totp">
                    <QrCode :text="data.uri" :label="t('totp_qr')" :size="184" />
                    <div class="ui-stack-s">
                        <p class="ui-muted">{{ t('totp_type') }}</p>
                        <CodeText :text="data.secret" :groups="4" :label="t('totp_key')" />
                    </div>
                </div>
            </li>
            <li>
                <form class="ui-stack" novalidate @submit.prevent="form.submit">
                    <TextField
                        v-model="code"
                        code
                        width="s"
                        inputmode="numeric"
                        autocomplete="one-time-code"
                        :label="t('totp_code')"
                        :hint="t('totp_code_hint')"
                        :error="form.errors['code']"
                    />
                    <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
                    <div>
                        <Button kind="filled" type="submit" :busy="form.busy">{{
                            t('second_step_switch_on')
                        }}</Button>
                    </div>
                </form>
            </li>
        </ol>
    </AsyncView>
</template>

<style>
.c-totp {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-16) var(--kds-space-24);
    margin-block-start: var(--kds-space-12);
}

.c-totp > .ui-stack-s {
    flex: 1 1 12rem;
    min-inline-size: 0;
}

.c-codes {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(9.5rem, 1fr));
    gap: var(--kds-space-8) var(--kds-space-24);
    padding: var(--kds-space-16);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-m);
    font-family: ui-monospace, 'SF Mono', 'Cascadia Mono', 'Roboto Mono', 'Noto Sans Mono', monospace;
}

.c-codes code {
    font: inherit;
}
</style>
