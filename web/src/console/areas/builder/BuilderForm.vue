<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useForm } from '../forms/form';
import BuilderView from './BuilderView.vue';
import { type Opened, useBuilding } from './saving';

// A form that has arrived: from here on it is checked and saved, as long as the page is open.
const props = defineProps<{ opened: Opened }>();
const context = useForm();
useBuilding(context, props.opened);
</script>

<template>
    <BuilderView :name="context.form.name" :above="context.above()" :draft="context.at('draft')" />
</template>
