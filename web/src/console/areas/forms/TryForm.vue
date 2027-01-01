<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, shallowRef, watchEffect } from 'vue';
import { formatList } from '@/lib/i18n';
import { type OpenedForm, OpenForm } from '@/fill';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconReplay, iconSmartphone, iconViewColumn } from '@/ui/icons/icons';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import Select from '@/ui/Select.vue';
import { faultsOf, noteFaults } from './faults';
import { languageFor } from './schema';
import type { TrialFiles } from './trial';
import { f } from './words';

// A form with the same screens as on a phone, and the choice of its size and language above it. Nothing is kept or
// sent. `which` names the XForm, by its fingerprint or its text.
const props = defineProps<{ source: { xform: string } & TrialFiles; which: string }>();
defineEmits<{ leave: [] }>();

const SMALL = matchMedia('(max-width: 45em)').matches;
const size = ref<'phone' | 'wide'>('phone');
const opened = shallowRef<OpenedForm | null>(null);
const turn = ref(0);
const which = computed(() => ({ xform: props.which }));
const faults = computed(() => faultsOf(which.value));
watchEffect(() => {
    if (opened.value) noteFaults(which.value, opened.value.session);
});
const languages = computed(() => (opened.value?.form.languages ?? []).map((l) => l.name).filter(Boolean));
const language = ref('');

function start(form: OpenedForm) {
    opened.value = form;
    // The reader's own language, or the one chosen before "Start again".
    const names = form.form.languages.map((l) => l.name);
    const first = names.includes(language.value) ? language.value : languageFor(names, form.session.language);
    say(first);
}
function say(name: string | undefined) {
    if (!name || !opened.value) return;
    language.value = name;
    opened.value.session.setLanguage(name);
}
function again() {
    opened.value = null;
    turn.value++;
}
</script>

<template>
    <div class="try-tools">
        <SegmentedControl
            v-if="!SMALL"
            v-model="size"
            :label="f('try_size')"
            :options="[
                { value: 'phone', label: f('try_phone'), icon: iconSmartphone },
                { value: 'wide', label: f('try_wide'), icon: iconViewColumn },
            ]"
        />
        <Select
            v-if="languages.length > 1"
            :label="f('try_language')"
            :model-value="language"
            :options="languages.map((l) => ({ value: l, label: l }))"
            @update:model-value="say"
        />
        <Button kind="text" :icon="iconReplay" @click="again">{{ f('try_again') }}</Button>
    </div>
    <Banner v-if="source.invented.size" tone="info" class="c-after-head">
        {{ f('try_invented', { names: formatList([...source.invented]) }) }}
    </Banner>
    <Banner
        v-if="faults.length"
        tone="error"
        class="c-after-head"
        :heading="f('rules_fail', { n: faults.length })"
    >
        <ul class="form-points">
            <li v-for="{ name, reason } in faults" :key="name">
                <strong>{{ name }}</strong>: <span lang="en">{{ reason }}</span>
            </li>
        </ul>
        <slot name="faults" />
    </Banner>
    <div :class="['try-screen', `try-${size}`]">
        <OpenForm
            :key="turn"
            embedded
            purpose="preview"
            :source="source"
            :options="{ mode: 'new' }"
            @opened="start"
            @leave="$emit('leave')"
        />
    </div>
</template>

<style>
.try-tools {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--kds-space-12) var(--kds-space-16);
    margin-block-end: var(--kds-space-24);
}

.try-tools > .ui-field {
    flex: 1 1 9rem;
    max-inline-size: 16rem;
}

.try-screen {
    overflow: hidden;
    /* The button for the next question is in sight without scrolling, on most screens. */
    block-size: clamp(28rem, calc(100vh - 22rem), 46rem);
    block-size: clamp(28rem, calc(100dvh - 22rem), 46rem);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
}

/* The bar at the bottom of the page needs room as well. */
@media (max-width: 45em) {
    .try-screen {
        block-size: clamp(24rem, calc(100vh - 24rem), 46rem);
        block-size: clamp(24rem, calc(100dvh - 24rem), 46rem);
    }
}

/* As wide as a common phone. */
.try-phone {
    inline-size: min(100%, 24.5rem);
}

.try-wide {
    max-inline-size: 60rem;
}
</style>
