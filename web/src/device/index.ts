// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What the collection app's screens use. Everything below the screens: who uses this device, their
// encrypted stores, and sending and receiving (contracts/crypto-v1.md, osp-v1.md, stability-v1.md).
export {
    Device,
    type DeviceOptions,
    type Earlier,
    type Enrolment,
    type FoundSite,
    type Person,
} from './device';
export { type RecordProgress, SyncEngine, type SyncState } from './engine';
export { DeviceError, type DeviceErrorCode, codeOf, isCode } from './errors';
export type { Connection } from './stability/stability';
export { type EnrolmentLink, ownAddress, readCode, readLink, readTyped, showCode } from './sync/link';
export type * from './sync/messages';
export type { FormChoice } from './sync/reform';
export type { Topic } from './vault/context';
export type { StoredFile } from './vault/files';
export type { FormSummary, Sealing } from './vault/library';
export type { Question as SealingQuestion } from './vault/trust';
export { pinProblem } from './vault/pin';
export type { Answers, FarRequest, NewDraft, RecordSummary } from './vault/records';
export type { Line, ListView, Row } from './vault/rows';
export { type StorageState, keepStorage, storageState } from './vault/storage';
export type { Vault } from './vault/vault';
