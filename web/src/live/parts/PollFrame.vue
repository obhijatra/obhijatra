<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useId } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Icon from '@/ui/Icon.vue';
import { kindIcon, kindName } from '@/polls/kinds';
import { pictureUrl } from '@/polls/room';
import { theirs } from '@/polls/words';

// What stands around every poll: its kind, its question and its picture.
defineProps<{
    poll: LiveInteraction;
    /** Instead of its own title, for the question of a quiz. */
    title?: string | undefined;
    picture?: string | undefined;
    /** Beside the kind, for example which question it is. */
    note?: string | undefined;
}>();
const id = useId();
</script>

<template>
    <article class="p-poll" :aria-labelledby="id">
        <header class="p-poll-head">
            <p class="p-poll-kind">
                <Icon :icon="kindIcon(poll.kind)" size="s" />
                <span>{{ kindName(poll.kind) }}</span>
                <span v-if="note" class="p-poll-note ui-num">{{ note }}</span>
            </p>
            <h2 :id="id" class="p-poll-title" tabindex="-1" dir="auto" :lang="theirs">
                {{ title ?? poll.title }}
            </h2>
        </header>
        <img
            v-if="picture ?? poll.picture"
            class="p-poll-picture"
            :src="pictureUrl((picture ?? poll.picture)!)"
            alt=""
        />
        <slot :id="id" />
    </article>
</template>
