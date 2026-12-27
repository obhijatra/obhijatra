<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import ConfirmDialog from './ConfirmDialog.vue';
import { asked } from './dialogs';
import SnackbarHost from './SnackbarHost.vue';
import { useKeptFocus } from './use/keptFocus';

// Put this once in each part's App.vue; it shows what confirm() and showSnack() ask for, and looks after
// the focus of a control that goes away.
useKeptFocus();
</script>

<template>
    <ConfirmDialog
        v-if="asked[0]"
        :key="asked[0].id"
        v-bind="asked[0].question"
        @answer="asked[0]?.answer($event)"
    />
    <SnackbarHost />
</template>
