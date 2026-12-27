<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { common } from '@/lib/i18n/common';
import { digits, locale, LOCALES, setDigits, setLocale, type Locale } from '@/lib/i18n/strings';
import { formatPercent } from '@/lib/i18n/format';
import RadioGroup from './RadioGroup.vue';
import SegmentedControl from './SegmentedControl.vue';
import Select from './Select.vue';
import Switch from './Switch.vue';
import { type Appearance, appearance, scheme, setAppearance, TEXT_SIZES, type TextSize } from './theme/theme';

// Language, colours and text size on this device; the same settings in every part of the website.
// Each language is named in itself, for people who cannot read the one on screen.
const NAMES: Record<Locale, string> = { en: 'English', bn: 'বাংলা' };
defineProps<{ languages?: readonly Locale[] | undefined }>();
</script>

<template>
    <div class="ui-stack-l">
        <RadioGroup
            :label="common('language')"
            :options="(languages ?? LOCALES).map((l) => ({ value: l, label: NAMES[l] }))"
            :model-value="locale"
            @update:model-value="$event && setLocale($event)"
        />
        <Switch
            v-if="locale === 'bn'"
            :label="common('digits_bengali')"
            :model-value="digits === 'bengali'"
            @update:model-value="setDigits($event ? 'bengali' : 'latin')"
        />
        <div class="ui-stack-s">
            <p class="ui-label" aria-hidden="true">{{ common('theme') }}</p>
            <SegmentedControl
                :label="common('theme')"
                :options="[
                    { value: null, label: common('theme_system') },
                    { value: 'light', label: common('theme_light') },
                    { value: 'dark', label: common('theme_dark') },
                ]"
                :model-value="appearance.scheme"
                @update:model-value="setAppearance({ scheme: $event as Appearance['scheme'] })"
            />
        </div>
        <Switch
            :label="common('high_visibility')"
            :hint="common('high_visibility_hint')"
            :model-value="scheme.endsWith('-hc')"
            @update:model-value="setAppearance({ contrast: $event ? 'high' : 'normal' })"
        />
        <Select
            width="s"
            :label="common('text_size')"
            :options="TEXT_SIZES.map((t) => ({ value: t, label: formatPercent(t / 100) }))"
            :model-value="appearance.text"
            @update:model-value="setAppearance({ text: ($event ?? 100) as TextSize })"
        />
    </div>
</template>
