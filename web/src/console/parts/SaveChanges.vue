<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import { t } from '../words';

// The button that saves a form about something that exists. It is filled once something has changed. It
// is never disabled: then nobody could find out with the keyboard why nothing can be saved.
defineProps<{
    dirty: boolean;
    busy: boolean;
    /** Something new: there is nothing yet that could have changed, so the button is filled at once. */
    fresh?: boolean | undefined;
    label?: string | undefined;
}>();
</script>

<template>
    <Button :kind="dirty || fresh ? 'filled' : 'outlined'" type="submit" :busy="busy">
        {{ label ?? common('save') }}
    </Button>
    <span v-if="dirty && !fresh" class="ui-caption ui-muted">{{ t('not_saved_yet') }}</span>
</template>
