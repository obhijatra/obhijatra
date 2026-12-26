<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useTemplateRef } from 'vue';
import { formatTime } from '@/lib/i18n/format';
import { tag } from '@/lib/i18n/locale';
import IconButton from '@/ui/IconButton.vue';
import { iconSchedule } from '@/ui/icons/icons';
import { readTime } from '../typed';
import { t } from '../wording';
import '@/ui/styles/box.css';

// A time of day on the 24-hour clock. Typed in any common way, or chosen with the device's own clock.
const props = defineProps<{ text: string }>();
const emit = defineEmits<{ typing: [text: string]; put: [text: string]; leave: [] }>();
defineOptions({ inheritAttrs: false });

const clock = useTemplateRef<HTMLInputElement>('clock');
const input = useTemplateRef<HTMLInputElement>('input');

const at = computed(() => {
    const read = readTime(props.text);
    return 'value' in read ? read.value : null;
});
/** "14:05 · 2:05 pm", because people who write 2:05 for the afternoon see at once that it was not understood. */
const words = computed(() => {
    if (!at.value) return null;
    const moment = new Date(`2000-01-01T${at.value}`);
    const halves = new Intl.DateTimeFormat(tag(), {
        hour: 'numeric',
        minute: '2-digit',
        hour12: true,
        ...(tag().startsWith('bn') ? { dayPeriod: 'short' } : {}),
    });
    return `${formatTime(moment)} · ${halves.format(moment)}`;
});

function choose() {
    try {
        clock.value?.showPicker();
    } catch {
        input.value?.focus();
    }
}

function picked(e: Event) {
    const { value } = e.target as HTMLInputElement;
    if (value) emit('put', formatTime(new Date(`2000-01-01T${value}`)));
}
</script>

<template>
    <div>
        <span class="ui-box fill-time">
            <input
                ref="input"
                class="fill-input ui-num"
                type="text"
                autocomplete="off"
                enterkeyhint="next"
                :placeholder="t('time_example')"
                :value="text"
                v-bind="$attrs"
                @input="emit('typing', ($event.target as HTMLInputElement).value)"
                @blur="emit('leave')"
            />
            <!-- Lies unseen under the button, where browsers hang the clock they open. -->
            <input
                ref="clock"
                class="fill-time-clock"
                type="time"
                tabindex="-1"
                aria-hidden="true"
                :value="at?.slice(0, 5)"
                @change="picked"
            />
            <IconButton :icon="iconSchedule" :label="t('time_choose')" @click="choose" />
        </span>
        <p v-if="words" class="ui-field-note">{{ words }}</p>
    </div>
</template>

<style>
.fill-time {
    position: relative;
    max-inline-size: 16rem;
}

.fill-time-clock {
    position: absolute;
    inset-block: 0;
    inset-inline-end: 0;
    inline-size: 3rem;
    opacity: 0;
    pointer-events: none;
}
</style>
