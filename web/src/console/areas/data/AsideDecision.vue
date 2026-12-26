<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { useProject } from '../../project';
import DecisionDialog from './DecisionDialog.vue';
import { reasonHelp, reasonText } from './reasons';
import { d } from './words';

// Above a record that was put aside: why, and the two ways on.
defineProps<{
    id: string;
    reason: string;
    /** The page that shows the other record with the same ID beside it, if there is one. */
    twin?: string | undefined;
}>();
const emit = defineEmits<{ decided: [] }>();
const { can } = useProject();
const asking = ref<'accept' | 'refuse' | null>(null);
function done() {
    asking.value = null;
    emit('decided');
}
</script>

<template>
    <Banner tone="warning" :heading="reasonText(reason)">
        {{ d('aside_meaning') }} {{ reasonHelp(reason) }}
        <template v-if="twin || can('submission.review')" #actions>
            <Button v-if="twin" kind="text" :to="twin">{{ d('twin') }}</Button>
            <template v-if="can('submission.review')">
                <Button kind="text" @click="asking = 'accept'">{{ d('accept') }}</Button>
                <Button kind="text" @click="asking = 'refuse'">{{ d('refuse') }}</Button>
            </template>
        </template>
    </Banner>
    <DecisionDialog
        v-if="asking"
        :ids="[id]"
        :accept="asking === 'accept'"
        @done="done"
        @close="asking = null"
    />
</template>
