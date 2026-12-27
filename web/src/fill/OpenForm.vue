<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import {
    computed,
    defineAsyncComponent,
    onBeforeUnmount,
    ref,
    shallowRef,
    useAttrs,
    useTemplateRef,
} from 'vue';
import type Filler from './FormFiller.vue';
import type { SessionOptions } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Spinner from '@/ui/Spinner.vue';
import { type FormSource, openForm, openingProblem, type OpenedForm } from './open';
import Disclosure from './parts/Disclosure.vue';
import { t } from './wording';

defineOptions({ inheritAttrs: false });

const FormFiller = defineAsyncComponent(() => import('./FormFiller.vue'));
const RecordView = defineAsyncComponent(() => import('./RecordView.vue'));

// Fetches the engine, opens the form and closes it again at the end. Everything else is passed on.
const props = defineProps<{ source: FormSource; options: SessionOptions }>();
const emit = defineEmits<{ opened: [form: OpenedForm]; leave: [] }>();
const attrs = useAttrs();
/** Whether this is the whole window rather than a part of a page. */
const whole = computed(() => !attrs.embedded && props.options.mode !== 'view');
const opened = shallowRef<OpenedForm | null>(null);
const problem = ref<{ words: string; details: string } | null>(null);
let gone = false;

async function open() {
    problem.value = null;
    try {
        const form = await openForm(props.source, props.options);
        if (gone) return form.session.close();
        opened.value = form;
        emit('opened', form);
    } catch (e) {
        await t.load();
        problem.value = { words: openingProblem(e), details: e instanceof Error ? e.message : String(e) };
    }
}
void open();
const filler = useTemplateRef<InstanceType<typeof Filler>>('filler');
/** Saves what is on the screen now, before the caller locks or closes it. False when that did not work. */
const keep = async (): Promise<boolean> => (await filler.value?.keep()) ?? true;
/** Ends as the cross in the bar does: saves, then `leave`. */
const close = async (): Promise<void> => await filler.value?.saveAndLeave();
defineExpose({ keep, close });
onBeforeUnmount(() => {
    gone = true;
    opened.value?.session.close();
});
</script>

<template>
    <template v-if="opened">
        <RecordView
            v-if="opened.session.mode === 'view'"
            v-bind="{ ...$attrs, ...opened }"
            :files="source.files"
        >
            <template v-if="$slots.beside" #beside="slot"><slot name="beside" v-bind="slot" /></template>
        </RecordView>
        <FormFiller
            v-else
            ref="filler"
            v-bind="{ ...$attrs, ...opened }"
            :files="source.files"
            @leave="emit('leave')"
        >
            <template v-if="$slots.finished" #finished="slot"
                ><slot name="finished" v-bind="slot"
            /></template>
            <template v-if="$slots.help" #help><slot name="help" /></template>
        </FormFiller>
    </template>
    <component :is="whole ? 'main' : 'div'" v-else-if="problem" class="fill-unopened">
        <component :is="whole ? 'h1' : 'h2'" class="ui-title">{{ t('open_heading') }}</component>
        <Banner tone="error">
            {{ problem.words }}
            <template #actions>
                <Button kind="text" @click="open">{{ common('try_again') }}</Button>
                <Button kind="text" @click="emit('leave')">{{ common('close') }}</Button>
            </template>
        </Banner>
        <Disclosure :label="t('open_details')">
            <p class="ui-caption" lang="en">{{ problem.details }}</p>
        </Disclosure>
    </component>
    <div v-else class="fill-unopened fill-opening" role="status">
        <Spinner /><span>{{ common('loading') }}</span>
    </div>
</template>

<style>
.fill-unopened {
    display: grid;
    gap: var(--kds-space-12);
    max-inline-size: var(--kds-size-sheet-max);
    margin-inline: auto;
    padding: var(--kds-space-32) var(--kds-space-page);
    overflow-wrap: anywhere;
}

.fill-opening {
    grid-auto-flow: column;
    align-items: center;
    justify-content: center;
}
</style>
