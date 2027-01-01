<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { address, call } from '@/lib/api/client';
import type { BackupItem, BackupsOut } from '@/lib/api/types.gen';
import { errorText, formatBytes, formatDateTime } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import CodeText from '@/ui/CodeText.vue';
import { confirm } from '@/ui/dialogs';
import IconButton from '@/ui/IconButton.vue';
import { iconDelete, iconDownload, iconFolderZip, iconWarning } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import { showSnack } from '@/ui/snackbar';
import { saveFrom } from '../../save';
import { s } from './words';

// The files in the folder for backups.
const props = defineProps<{
    of: BackupsOut;
    /** How many of them could bring everything back. */
    complete: number;
}>();
const emit = defineEmits<{ changed: [] }>();

function about(i: BackupItem): string[] {
    const size = formatBytes(i.bytes);
    if (i.broken) return [size, s('item_broken')];
    const lines = [
        s(
            i.kind === 'before-update'
                ? 'item_update'
                : i.kind === 'manual'
                  ? 'item_manual'
                  : 'item_scheduled',
            {
                size,
            },
        ),
    ];
    if (i.other) lines.push(s('item_other'));
    if (i.opens !== 'present') lines.push(s(i.opens ? 'item_older' : 'item_server_only'));
    return lines;
}
const when = (i: BackupItem) => formatDateTime(i.made_at, 'short');
const at = (i: BackupItem) => ({ path: { name: i.name } });
const save = (i: BackupItem) =>
    saveFrom(address('GET /api/v1/backups/{name}', at(i))).catch((e) => showSnack(errorText(e)));

async function remove(i: BackupItem) {
    const last = props.complete === 1 && !i.broken && !i.other && i.files;
    const yes = await confirm({
        title: s('remove_title', { when: when(i) }),
        text: s(last ? 'remove_last' : 'remove_text'),
        confirm: s('remove_do'),
        danger: true,
        work: () => call('DELETE /api/v1/backups/{name}', at(i)),
    });
    if (!yes) return;
    showSnack(s('removed'));
    emit('changed');
}
</script>

<template>
    <Banner v-if="of.away || of.unreadable" tone="error">{{
        s(of.away ? 'kept_away' : 'kept_unreadable')
    }}</Banner>
    <template v-else>
        <Banner v-if="of.same_disk" :heading="s('same_disk')">{{ s('same_disk_text') }}</Banner>
        <p v-if="!of.items.length">{{ s('kept_none') }}</p>
        <ul v-else class="ui-list">
            <ListRow
                v-for="i in of.items"
                :key="i.name"
                :title="when(i)"
                :icon="i.broken ? iconWarning : iconFolderZip"
            >
                <template #note>
                    <span v-for="line in about(i)" :key="line" class="c-backup-line">{{ line }}</span>
                </template>
                <template #end>
                    <!-- With large letters on a small phone one button stands above the other. -->
                    <span class="ui-cluster">
                        <IconButton
                            v-if="!i.broken"
                            :icon="iconDownload"
                            :label="s('download', { when: when(i) })"
                            @click="save(i)"
                        />
                        <IconButton
                            :icon="iconDelete"
                            :label="s('remove', { when: when(i) })"
                            @click="remove(i)"
                        />
                    </span>
                </template>
            </ListRow>
        </ul>
        <dl class="c-facts">
            <dt>{{ s('folder') }}</dt>
            <dd><CodeText :text="of.folder" :label="s('folder')" /></dd>
            <template v-if="of.free !== null">
                <dt>{{ s('room_there') }}</dt>
                <dd>{{ formatBytes(of.free) }}</dd>
            </template>
        </dl>
    </template>
</template>

<style>
.c-backup-line {
    display: block;
}
</style>
