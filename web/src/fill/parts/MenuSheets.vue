<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import BottomSheet from '@/ui/BottomSheet.vue';
import AppearanceSettings from '@/ui/AppearanceSettings.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import { useFill } from '../context';
import { languageName } from '../language';
import { t } from '../wording';

// What the menu opens: the languages of the form, how the screen looks, and help.
const kind = defineModel<'language' | 'looks' | 'help' | null>({ required: true });
const emit = defineEmits<{ language: [name: string] }>();
const fill = useFill();
const open = computed({
    get: () => kind.value !== null,
    set: (on) => {
        if (!on) kind.value = null;
    },
});
const titles = { language: 'form_language', looks: 'looks', help: 'help_title' } as const;
const languages = computed(() =>
    fill.form.languages.map((l) => ({ value: l.name, label: languageName(l.name) })),
);
const HELP = ['help_move', 'help_saved', 'help_contents', 'help_problem'] as const;
</script>

<template>
    <BottomSheet v-if="kind" v-model:open="open" :title="t(titles[kind])">
        <RadioGroup
            v-if="kind === 'language'"
            rows
            hide-label
            :label="t('form_language')"
            :options="languages"
            :model-value="fill.session.language"
            @update:model-value="$event && emit('language', $event)"
        />
        <AppearanceSettings v-else-if="kind === 'looks'" />
        <!-- In a low window this scrolls, and the arrow keys need something to stand on. -->
        <div v-else class="ui-stack" role="group" tabindex="0" :aria-label="t('help_title')">
            <slot name="help" />
            <p v-for="key in HELP" :key="key">{{ t(key) }}</p>
        </div>
    </BottomSheet>
</template>
