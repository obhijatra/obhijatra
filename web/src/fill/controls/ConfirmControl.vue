<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Checkbox from '@/ui/Checkbox.vue';
import { useFill } from '../context';
import { t } from '../wording';
import type { ControlProps } from './control';

// "I have read this": a tick that says the person has seen something.
defineProps<ControlProps<'acknowledge'>>();
const fill = useFill();
</script>

<template>
    <Checkbox
        row
        :label="t('acknowledge')"
        :model-value="question.value"
        :aria-describedby="[attrs['aria-labelledby'], attrs['aria-describedby']].filter(Boolean).join(' ')"
        :aria-required="attrs['aria-required']"
        :aria-invalid="attrs['aria-invalid']"
        @update:model-value="fill.give(question, $event)"
    />
</template>
