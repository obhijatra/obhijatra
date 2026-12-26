<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
// A sentence with something inside it that is more than text, such as a link:
//
//     <Phrase :of="t.pieces('accept')"><template #rules><a href="…">…</a></template></Phrase>
//
// where the wording is "I accept the {rules}". The wording decides where in the sentence it stands,
// which is not the same place in every language.
defineProps<{ of: (string | { name: string })[] }>();
</script>

<template>
    <template v-for="(piece, i) in of" :key="i"
        ><template v-if="typeof piece === 'string'">{{ piece }}</template
        ><slot v-else :name="piece.name"
    /></template>
</template>
