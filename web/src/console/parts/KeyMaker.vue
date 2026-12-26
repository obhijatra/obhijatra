<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, onMounted, ref, shallowRef, useTemplateRef } from 'vue';
import { formatDate } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import { iconCheckCircle, iconDownload, iconKey, iconPrint } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import TextField from '@/ui/TextField.vue';
import { useSubmit, useUnsaved } from '../form';
import { keyFile, keyFileName, type KeyPair, makeKey } from '../keyfile';
import { siteName } from '../session';
import { saveAs } from '../save';
import KeyInput from './KeyInput.vue';
import KeyPaper from './KeyPaper.vue';
import { k, keyProblem } from './keys';

// Makes a key, lets its holder save it as a file and on paper, and goes on only when they have shown
// that they have it. The secret part is on this page alone and is gone when the page is left.
const props = defineProps<{
    /** Whose key it is, as a proposal. */
    holder?: string | undefined;
    /** What the last button does with the public part. */
    use: string;
}>();
const emit = defineEmits<{
    made: [key: { recipient: string; fingerprint: string; holder: string }];
    stop: [];
}>();

const holder = ref(props.holder ?? '');
const pair = shallowRef<KeyPair | null>(null);
const made = ref(0);
const kept = ref(false);
const other = ref<string>();
const heading = useTemplateRef<HTMLElement>('heading');
const first = useTemplateRef('first');
onMounted(() => first.value?.focus());

const form = useSubmit(
    ['holder'],
    async () => {
        try {
            pair.value = await makeKey();
        } catch (e) {
            failure.value = keyProblem(e);
            return;
        }
        made.value = Date.now();
        await nextTick();
        heading.value?.focus();
    },
    () => ({ holder: holder.value.trim() ? undefined : k('holder_empty') }),
);
const failure = ref<string>();
useUnsaved(() => pair.value !== null);

function save() {
    const { fingerprint } = pair.value!;
    const about = [
        k('file_title'),
        `${k('holder')}: ${holder.value.trim()}`,
        `${k('paper_site')}: ${siteName.value}`,
        `${k('made_on')}: ${formatDate(made.value)}`,
        `${k('fingerprint')}: ${fingerprint}`,
        k('file_rule'),
    ];
    const text = keyFile(pair.value!, about);
    saveAs(new Blob([text], { type: 'text/plain' }), keyFileName(holder.value, fingerprint));
}
const print = () => window.print();

function prove(key: KeyPair) {
    kept.value = key.secret === pair.value!.secret;
    other.value = kept.value ? undefined : k('proof_other', { fingerprint: key.fingerprint });
}

function finish() {
    const { recipient, fingerprint } = pair.value!;
    pair.value = null;
    emit('made', { recipient, fingerprint, holder: holder.value.trim() });
}
</script>

<template>
    <form v-if="!pair" class="ui-stack-l" novalidate @submit.prevent="form.submit">
        <TextField
            ref="first"
            v-model="holder"
            :label="k('holder')"
            :hint="k('holder_hint')"
            :error="form.errors['holder']"
        />
        <Banner v-if="failure" tone="error">{{ failure }}</Banner>
        <div class="c-form-actions">
            <Button kind="tonal" type="submit" :icon="iconKey" :busy="form.busy">{{ k('make') }}</Button>
            <Button kind="text" @click="emit('stop')">{{ k('make_not') }}</Button>
        </div>
    </form>
    <div v-else class="ui-stack-l">
        <div class="ui-stack-s">
            <h3 ref="heading" class="ui-title-s" tabindex="-1">
                {{ k('made_for', { name: holder.trim() }) }}
            </h3>
            <p class="ui-muted">{{ k('fingerprint') }}</p>
            <CodeText :text="pair.fingerprint" :label="k('fingerprint')" large />
        </div>
        <ol class="c-steps">
            <li>
                <div class="ui-stack-s">
                    <p class="ui-strong">{{ k('step_save') }}</p>
                    <p class="ui-muted">{{ k('step_save_text') }}</p>
                    <div class="ui-cluster">
                        <Button :icon="iconDownload" @click="save">{{ k('save_file') }}</Button>
                        <Button :icon="iconPrint" @click="print">{{ k('print') }}</Button>
                    </div>
                </div>
            </li>
            <li>
                <div class="ui-stack-s">
                    <p class="ui-strong">{{ k('step_prove') }}</p>
                    <p class="ui-muted">{{ k('step_prove_text') }}</p>
                    <StatusChip v-if="kept" tone="success" :icon="iconCheckCircle">{{
                        k('proved')
                    }}</StatusChip>
                    <template v-else>
                        <KeyInput :label="k('proof_file')" @key="prove" @clear="other = undefined" />
                        <Banner v-if="other" tone="error">{{ other }}</Banner>
                    </template>
                </div>
            </li>
        </ol>
        <div class="c-form-actions">
            <Button kind="filled" :disabled="!kept" @click="finish">{{ use }}</Button>
            <Button kind="text" @click="((pair = null), emit('stop'))">{{ k('make_drop') }}</Button>
        </div>
        <KeyPaper :of="pair" :holder="holder.trim()" :made="made" />
    </div>
</template>
