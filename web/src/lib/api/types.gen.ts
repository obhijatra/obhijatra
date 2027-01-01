// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
// Generated from server/internal/httpapi. Do not edit: change the Go types, then run
// go test ./internal/httpapi -run TestTypeScript -update

export type Cap =
  | 'site.manage'
  | 'people.read'
  | 'people.manage'
  | 'roles.manage'
  | 'projects.create'
  | 'audit.read'
  | 'backup.manage'
  | 'servers.manage'
  | 'project.read'
  | 'project.manage'
  | 'team.read'
  | 'team.manage'
  | 'devices.manage'
  | 'form.read'
  | 'form.edit'
  | 'form.publish'
  | 'form.delete'
  | 'links.manage'
  | 'submission.create'
  | 'submission.read'
  | 'submission.edit'
  | 'submission.review'
  | 'submission.delete'
  | 'submission.export'
  | 'submission.summary'
  | 'list.read'
  | 'list.edit'
  | 'list.manage'
  | 'message.send'
  | 'hooks.manage'
  | 'live.host'
  | 'live.lead'
  | 'live.results'
  | 'apikey.create';

export interface AcceptIn {
  token: string;
  password: string;
}

export interface AuditCheck {
  ok: boolean;
  entries: number;
  problem: string;
}

export interface AuditEntry {
  seq: number;
  at: number;
  actor_kind: string;
  actor_id: string;
  actor_name: string;
  action: string;
  object_kind: string;
  object_id: string;
  object_name: string;
  project: string;
  details: unknown;
  ip: string;
}

export interface AuditPage {
  entries: AuditEntry[];
  before: number;
}

export interface BackupCode {
  code: string;
  since: number;
}

export interface BackupCodeKept {
  since: number;
}

export interface BackupDoing {
  since: number;
  doing: string;
  done: number;
  total: number;
}

export interface BackupItem {
  name: string;
  bytes: number;
  made_at: number;
  kind: string;
  version: string;
  files: boolean;
  opens: string;
  other: boolean;
  broken: boolean;
}

export interface BackupKeyIn {
  key: string;
}

export interface BackupLock {
  kind: string;
  since: number;
  fingerprint: string;
}

export interface BackupMade {
  name: string;
  at: number;
  bytes: number;
  tried: boolean;
  records: number;
  files: number;
  missing: number;
  audit_broken: boolean;
  took_ms: number;
}

export interface BackupSettings {
  every: string;
  at: string;
  weekday: number;
  keep: number;
}

export interface BackupSettingsIn {
  every: string;
  at: string;
  weekday: number;
  keep: number;
  revision: string;
}

export interface BackupsOut {
  settings: BackupSettings;
  revision: string;
  lock: BackupLock | null;
  may_lock: boolean;
  folder: string;
  same_disk: boolean;
  away: boolean;
  free: number | null;
  items: BackupItem[];
  unreadable: boolean;
  doing: BackupDoing | null;
  good: BackupMade | null;
  failed: string;
  failed_at: number;
  concern: string;
  next: number;
  next_zone: string;
  clock: ClockOut;
}

export interface CertificateOut {
  until: number;
  renews: boolean;
  late: boolean;
}

export interface Change {
  path: string;
  level: string;
  code: string;
  from?: string;
  to?: string;
}

export interface Choice {
  value: string;
  label: Record<string, string>;
}

export interface ChoiceCount {
  value: string;
  count: number;
}

export interface Chore {
  id: string;
  at: number;
  failed: boolean;
}

export interface Clash {
  property: string;
  stored: string;
  arrived: string;
}

export interface ClockOut {
  now: number;
  time: string;
  zone: string;
}

export interface CodeIn {
  code: string;
}

export interface CollectorCount {
  account: string;
  name: string;
  count: number;
}

export interface CommandIn {
  type: string;
  since?: number;
  records?: string;
}

export interface ConfirmIn {
  password: string;
}

export interface Converter {
  name: string;
  version: string;
  warnings: string[];
}

export interface DayCount {
  day: string;
  count: number;
}

export interface DeviceCommand {
  id: string;
  type: string;
  records: string;
  created_at: number;
  delivered_at: number;
  finished_at: number;
  result: string;
}

export interface DeviceOut {
  id: string;
  person: string;
  person_name: string;
  platform: string;
  model: string;
  os: string;
  app: string;
  status: string;
  enrolled_at: number;
  last_seen_at: number;
  revoked_at: number;
  refuse_records: boolean;
  problems: string[];
  clock_skew: number;
  report: DeviceReport;
  arriving: number;
  refused: number;
  chain_gaps: number;
  chain_breaks: number;
  commands: DeviceCommand[];
}

export interface DevicePage {
  devices: DeviceOut[];
  before: string;
}

export interface DeviceReport {
  at: number;
  unsent: number;
  oldest_unsent: number;
  drafts: number;
  free_bytes: number;
}

export interface DraftWarning {
  code: string;
  about?: string;
}

export interface EnrolIn {
  hours: number;
}

export interface EnrolOut {
  code: string;
  url: string;
  expires_at: number;
}

export interface EntityRule {
  list: string;
  at: string;
  save_to: Record<string, string>;
  create: boolean;
  update: boolean;
}

export interface ExportIn {
  format: string;
  records: RecordSelection;
  fields?: string[];
  headers?: string;
  values?: string;
  language?: string;
  groups?: boolean;
  split?: boolean;
  system?: boolean;
  bom?: boolean;
  raw_formulas?: boolean;
  time_zone?: string;
}

export interface ExportOut {
  id: string;
  name: string;
}

export interface Field {
  path: string;
  kind: string;
  type?: string;
  control?: string;
  media?: string;
  appearance?: string;
  read_only?: boolean;
  required?: boolean;
  calculated?: boolean;
  meta?: boolean;
  label?: Record<string, string>;
  hint?: Record<string, string>;
  choices?: Choice[];
  choices_from?: string;
  choices_cut?: boolean;
}

export interface Flag {
  path: string;
  code: string;
}

export interface ForgottenIn {
  email: string;
}

export interface FormDraftIn {
  base: number;
  from?: string;
  xform: string;
  source?: string;
  source_name?: string;
  workbook?: string;
  unfinished?: boolean;
  converter: Converter;
  files: FormFileIn[];
  notes: string;
}

export interface FormDraftNote {
  id: string;
  version: string;
  saved_at: number;
  unfinished: boolean;
}

export interface FormDraftOut {
  draft: FormVersionDetail;
  saved_by: FormPersonOut;
  unfinished: boolean;
  changes: Change[];
  missing: NeededFile[];
  warnings: DraftWarning[];
  blocks: string[];
}

export interface FormEncryption {
  mode: string;
  recipients?: string[];
  holders?: string[];
}

export interface FormEncryptionIn {
  mode: string;
  recipients?: string[];
  holders?: string[];
  revision: string;
}

export interface FormFileIn {
  name: string;
  sha256?: string;
  list?: string;
}

export interface FormFileOut {
  name: string;
  type: string;
  sha256?: string;
  size?: number;
  list?: string;
}

export interface FormIn {
  name: string;
  status: string;
  access: string;
  settings: FormSettings;
  revision: string;
}

export interface FormNew {
  name: string;
  draft: FormDraftIn;
}

export interface FormOut {
  id: string;
  project: string;
  xml_form_id: string;
  name: string;
  status: string;
  access: string;
  people: number;
  settings: FormSettings;
  encryption: FormEncryption;
  version_id: string;
  version: string;
  published_at: number;
  draft: FormDraftNote | null;
  records: number | null;
  last_at: number | null;
  kept: number | null;
  created_at: number;
  updated_at: number;
  revision: string;
}

export interface FormPeopleIn {
  access: string;
  people: string[];
  revision: string;
}

export interface FormPeopleOut {
  access: string;
  people: FormPersonOut[];
  revision: string;
}

export interface FormPersonOut {
  id: string;
  name: string;
}

export interface FormSettings {
  auto_send: boolean;
  keep_sent_days: number;
  allow_edit_sent: boolean;
}

export interface FormVersionDetail {
  version: FormVersionOut;
  files: FormFileOut[];
  has_workbook: boolean;
  schema: Schema | null;
}

export interface FormVersionOut {
  id: string;
  version: string;
  state: string;
  title: string;
  notes: string;
  xform: string;
  xform_size: number;
  source?: string;
  source_name?: string;
  converter: Converter;
  saved_at: number;
  published_at: number;
  published_by: string;
}

export interface HookAgain {
  messages: number;
}

export interface HookHeader {
  name: string;
  value?: string | null;
}

export interface HookIn {
  name: string;
  url: string;
  form: string;
  events: string[];
  answers: string;
  fields: string[];
  headers: HookHeader[];
  revision: string;
}

export interface HookMade {
  hook: HookOut;
  secret: string;
}

export interface HookMessage {
  id: string;
  kind: string;
  record: string;
  form: string;
  rev: number;
  state: string;
  attempts: number;
  next: number;
  status: number;
  problem: string;
  answer: string;
  hidden: boolean;
  took_ms: number;
  tried_at: number;
  created_at: number;
  finished_at: number;
}

export interface HookMessages {
  messages: HookMessage[];
  more: boolean;
}

export interface HookNew {
  name: string;
  url: string;
  form: string;
  events: string[];
  answers: string;
  fields: string[];
  headers: HookHeader[];
}

export interface HookOut {
  id: string;
  project: string;
  name: string;
  url: string;
  form: string;
  events: string[];
  answers: string;
  fields: string[];
  headers: string[];
  status: string;
  stopped_why: string;
  failures: number;
  rest_until: number;
  refused: number;
  waiting: number;
  missed: number;
  old_secret_until: number;
  created_at: number;
  updated_at: number;
  last_ok_at: number;
  revision: string;
}

export interface HookSecret {
  secret: string;
}

export interface HooksOut {
  hooks: HookOut[];
  most: number;
  may_answers: boolean;
}

export interface Info {
  id: Cap;
  scope: string;
  group: string;
  sensitive: boolean;
  needs?: Cap[];
}

export interface InvitationOut {
  name: string;
  email: string;
  site: string;
}

export interface KeyMade {
  key: KeyOut;
  secret: string;
}

export interface KeyNew {
  name: string;
  capabilities: Cap[];
  project?: string;
  expires_at: number;
}

export interface KeyOut {
  id: string;
  name: string;
  hint: string;
  capabilities: Cap[];
  project: string;
  created_at: number;
  expires_at: number;
  last_used_at: number;
}

export interface KeysOut {
  keys: KeyOut[];
  can: Cap[];
}

export interface LinkIn {
  end_old?: boolean;
}

export interface LinkOut {
  kind: string;
  url: string;
  expires_at: number;
}

export interface LinkSettings {
  mode: string;
  opens_at: number;
  closes_at: number;
  max_records: number;
  per_hour: number;
  question: boolean;
  keep_drafts: boolean;
  share_lists: boolean;
  max_file_mb: number;
  intro: string;
  thanks: string;
  follow: string;
  list: string;
  prefill: Record<string, string>;
}

export interface ListAssignIn {
  rows: string[];
  owner: string;
}

export interface ListAssignOut {
  changed: number;
}

export interface ListForm {
  id: string;
  name: string;
  reads: boolean;
  writes: boolean;
}

export interface ListHeld {
  id: string;
  row: string;
  reason: string;
  problem: boolean;
  label: string;
  data: Record<string, string>;
  row_label: string;
  submission: string;
  by: string;
  by_name: string;
  held_at: number;
  expires_at: number;
}

export interface ListHeldIn {
  label?: string;
}

export interface ListHeldPage {
  held: ListHeld[];
  more: boolean;
}

export interface ListImportChange {
  property: string;
  before: string;
  after: string;
}

export interface ListImportColumn {
  index: number;
  name: string;
  use: string;
}

export interface ListImportOut {
  applied: boolean;
  rows: number;
  created: number;
  updated: number;
  unchanged: number;
  refused: number;
  columns: ListImportColumn[];
  problems: ListImportProblem[];
  preview: ListImportRow[];
}

export interface ListImportProblem {
  line: number;
  code: string;
  column: string;
}

export interface ListImportRow {
  line: number;
  new: boolean;
  label: string;
  changes: ListImportChange[];
}

export interface ListIn {
  title: string;
  settings: ListSettings;
  revision: string;
}

export interface ListName {
  id: string;
  name: string;
  title: string;
  properties: string[];
}

export interface ListNew {
  name: string;
  title: string;
  properties: string[];
  settings: ListSettings;
}

export interface ListOut {
  id: string;
  project: string;
  name: string;
  title: string;
  properties: string[];
  settings: ListSettings;
  created_at: number;
  rows: number | null;
  conflicts: number | null;
  held: number | null;
  due: number | null;
  forms: ListForm[];
  revision: string;
}

export interface ListPropertiesIn {
  names: string[];
}

export interface ListRow {
  id: string;
  label: string;
  version: number;
  data: Record<string, string>;
  conflict: boolean;
  owner: string;
  owner_name: string;
  created_at: number;
  updated_at: number;
  deleted_at: number;
}

export interface ListRowHistory {
  steps: ListRowStep[];
  more: boolean;
}

export interface ListRowIn {
  version: number;
  label?: string | null;
  data?: Record<string, string>;
}

export interface ListRowNew {
  id?: string;
  label: string;
  data: Record<string, string>;
  owner?: string;
}

export interface ListRowStep {
  version: number;
  action: string;
  source: string;
  label: string;
  data: Record<string, string>;
  changed: string[];
  clashes: Clash[];
  conflict: boolean;
  parallel: boolean;
  submission: string;
  by: string;
  by_name: string;
  owner: string;
  owner_name: string;
  at: number;
}

export interface ListRows {
  rows: ListRow[];
  next: string;
}

export interface ListSettings {
  access: string;
  property: string;
  person_property: string;
  several?: boolean;
  approval: boolean;
  conflicts: string;
}

export interface LiveContent {
  options?: LiveOption[];
  min?: number;
  max?: number;
  other?: boolean;
  shuffle?: boolean;
  order?: string;
  figures?: string;
  length?: number;
  entries?: number;
  reactions?: boolean;
  show_names?: boolean;
  sort?: string;
  steps?: number;
  look?: string;
  low?: string;
  high?: string;
  rank?: number;
  speed?: boolean;
  board?: string;
  intro?: string;
  groups?: LiveLabel[];
  moderated?: boolean;
  down?: boolean;
  replies?: string;
  labels?: LiveLabel[];
  own_labels?: boolean;
  asking?: boolean;
  voting?: boolean;
  parts?: LivePart[];
  similar?: boolean;
  stays?: boolean;
  picture_first?: boolean;
}

export interface LiveControl {
  do: string;
  interaction: string;
  part: string;
  n: number;
  alone: boolean;
  to: string;
  text: string;
  minutes: number;
}

export interface LiveCopyIn {
  name: string;
}

export interface LiveCounts {
  joined: number;
  here: number;
  writing?: Record<string, number>;
}

export interface LiveDetail {
  session: LiveSessionOut;
  settings: LiveSettings;
  revision: string;
}

export interface LiveDraft {
  kind: string;
  title: string;
  picture: string;
  results: string;
  content: LiveContent;
}

export interface LiveFigures {
  joined: number;
  active: number;
  answers: number;
  entries: number;
  questions: number;
  replies: number;
  votes: number;
  reactions: number;
}

export interface LiveIn {
  settings: LiveSettings;
  revision: string;
}

export interface LiveInteraction {
  id: string;
  kind: string;
  title: string;
  picture?: string;
  state: string;
  results: string;
  position: number;
  content: LiveContent;
  step?: LiveStep | null;
  totals?: LiveTotals | null;
  revision?: string;
}

export interface LiveInteractionIn {
  draft: LiveDraft;
  revision: string;
}

export interface LiveItem {
  id?: string;
  interaction?: string;
  text: string;
  name?: string;
  at?: number;
  state?: string;
  label?: string;
  group?: string;
  up?: number;
  down?: number;
  reactions?: Record<string, number>;
  star?: boolean;
  held?: boolean;
  version?: string;
  editable_until?: number;
  replies?: LiveReply[];
}

export interface LiveItemsDo {
  ids: string[];
  seen: string[];
  do: string;
  to: string;
  text: string;
}

export interface LiveItemsDone {
  changed: string[];
}

export interface LiveLabel {
  id: string;
  name: string;
}

export interface LiveLink {
  text: string;
  url: string;
}

export interface LiveList {
  changed: number;
  items: LiveItem[];
  next?: string;
}

export interface LiveMade {
  id: string;
}

export interface LiveMe {
  name?: string | null;
  answers?: Record<string, LiveMyAnswer> | null;
  votes?: Record<string, LiveMyVote> | null;
  items?: LiveItem[] | null;
  replies?: LiveMyReply[] | null;
  quiz?: Record<string, LiveMyQuiz> | null;
}

export interface LiveMyAnswer {
  seq: number;
  value: unknown;
}

export interface LiveMyLast {
  right: boolean;
  points: number;
}

export interface LiveMyQuiz {
  points: number;
  place: number;
  of: number;
  right: number;
  n: number;
  last?: LiveMyLast | null;
}

export interface LiveMyReply {
  id: string;
  interaction: string;
  to: string;
  text: string;
  name?: string;
  state: string;
  at: number;
}

export interface LiveMyVote {
  vote?: number;
  reaction?: string;
}

export interface LiveNewShare {
  polls: string[];
  days: number;
}

export interface LiveNotice {
  text: string;
  until: number;
}

export interface LiveOption {
  id: string;
  text: string;
  picture?: string;
  correct?: boolean;
}

export interface LiveOrderIn {
  ids: string[];
}

export interface LivePage {
  sessions: LiveSessionOut[];
  more: boolean;
}

export interface LivePart {
  id: string;
  kind?: string;
  title: string;
  picture?: string;
  needed?: boolean;
  seconds?: number;
  options?: LiveOption[];
  min?: number;
  max?: number;
  other?: boolean;
  shuffle?: boolean;
  order?: string;
  figures?: string;
  length?: number;
  entries?: number;
  reactions?: boolean;
  show_names?: boolean;
  sort?: string;
  steps?: number;
  look?: string;
  low?: string;
  high?: string;
  rank?: number;
  speed?: boolean;
  board?: string;
  intro?: string;
  groups?: LiveLabel[];
  moderated?: boolean;
  down?: boolean;
  replies?: string;
  labels?: LiveLabel[];
  own_labels?: boolean;
  asking?: boolean;
  voting?: boolean;
  parts?: LivePart[];
  similar?: boolean;
  stays?: boolean;
  picture_first?: boolean;
}

export interface LivePlace {
  place: number;
  name: string;
  points: number;
}

export interface LiveReply {
  id: string;
  from: string;
  name?: string;
  text: string;
  at: number;
  state?: string;
  private?: boolean;
  held?: boolean;
  version?: string;
}

export interface LiveReplyIn {
  text: string;
  private: boolean;
}

export interface LiveSession {
  id: string;
  name: string;
  place: string;
  state: string;
  code: string;
  passcode: boolean;
  names: string;
  min_shown: number;
  language: string;
  theme: string;
  focus: string;
  links: LiveLink[];
  opens_at: number;
  closes_at: number;
  ended_at: number;
  keep_days: number;
  cleared_at: number;
  spelled: boolean;
}

export interface LiveSessionOut {
  id: string;
  project: string;
  name: string;
  place: string;
  state: string;
  code: string;
  opens_at: number;
  closes_at: number;
  ended_at: number;
  cleared_at: number;
  created_at: number;
  people: number;
  interactions: number;
}

export interface LiveSettings {
  name: string;
  place: string;
  code: string;
  passcode: string;
  names: string;
  min_shown: number;
  language: string;
  theme: string;
  opens_at: number;
  closes_at: number;
  links: LiveLink[];
  blocked: string[];
  keep_days: number;
}

export interface LiveShare {
  id: string;
  polls: string[];
  created_at: number;
  ends_at: number;
}

export interface LiveShareMade {
  share: LiveShare;
  secret: string;
}

export interface LiveShares {
  shares: LiveShare[];
}

export interface LiveState {
  rev: number;
  time: number;
  all?: boolean;
  session?: LiveSession | null;
  interactions?: LiveInteraction[];
  gone?: string[];
  notice?: LiveNotice | null;
  counts?: LiveCounts | null;
  me?: LiveMe | null;
}

export interface LiveStep {
  n?: number;
  of?: number;
  phase?: string;
  started_at?: number;
  ends_at?: number;
  asked?: number[];
  revealed?: boolean;
  part?: string;
  large?: boolean;
  item?: LiveItem | null;
}

export interface LiveTotals {
  people: number;
  few?: boolean;
  votes?: Record<string, number>;
  other?: number;
  words?: LiveWord[];
  left_out?: LiveWord[];
  mean?: number;
  points?: Record<string, number>;
  items?: number;
  waiting?: number;
  dismissed?: number;
  changed?: number;
  board?: LivePlace[];
  parts?: Record<string, LiveTotals>;
}

export interface LiveWord {
  text: string;
  n: number;
  blocked?: boolean;
}

export interface LiveWordIn {
  interaction: string;
  part: string;
  word: string;
  out: boolean;
}

export interface LoginIn {
  email: string;
  password: string;
  code?: string;
}

export interface MailIn {
  host: string;
  port: number;
  encryption: string;
  user: string;
  password: string;
  from: string;
  name: string;
  revision: string;
}

export interface MailOut {
  set: boolean;
  host: string;
  port: number;
  encryption: string;
  user: string;
  has_password: boolean;
  from: string;
  name: string;
  address: string;
  sent_at: number;
  failed_at: number;
  failed: string;
  waiting: number;
  revision: string;
}

export interface MailedOut {
  sent: boolean;
  why: string;
  said: string;
}

export interface Me {
  id: string;
  name: string;
  email: string;
  language: string;
  second_step: boolean;
  must_add_second_step: boolean;
  can: Cap[];
  whole: boolean;
  site: MeSite;
}

export interface MeIn {
  name?: string | null;
  language?: string | null;
}

export interface MeSite {
  id: string;
  name: string;
  url: string;
  fingerprint: string;
  version: string;
  languages: string[];
  live_names: string;
  live_names_fixed: boolean;
  spelled: boolean;
  certificate_page: string;
  mail: boolean;
}

export interface MessageDetail {
  message: MessageOut;
  receivers: ReceiverOut[];
}

export interface MessageNew {
  to: string;
  role: string;
  people: string[];
  title: string;
  body: string;
}

export interface MessageOut {
  id: string;
  to: string;
  role: string;
  names: string[];
  people: number;
  received: number;
  from: string;
  from_name: string;
  title: string;
  body: string;
  at: number;
}

export interface MessagePage {
  messages: MessageOut[];
  more: boolean;
}

export interface NeededFile {
  name: string;
  list?: string;
}

export interface NumberBin {
  from: number;
  to: number;
  count: number;
}

export interface NumberSummary {
  min: number;
  max: number;
  mean: number;
  median: number;
  approximate: boolean;
  bins: NumberBin[];
}

export interface OfficeOut {
  page: string;
  elsewhere: boolean;
  name: string;
  fingerprint: string;
  thumbprint: string;
  until: number;
}

export interface Outside {
  survey_apps: boolean;
  hook_hosts: string[];
}

export interface PasswordIn {
  current: string;
  password: string;
}

export interface Person {
  id: string;
  name: string;
  email: string;
  language: string;
  status: string;
  can_sign_in: boolean;
  password_ended: boolean;
  second_step: boolean;
  properties: Record<string, string>;
  roles: PersonRole[];
  devices: number;
  created_at: number;
  last_login_at: number;
  revision: string;
}

export interface PersonIn {
  name: string;
  email: string;
  language: string;
  status: string;
  properties: Record<string, string>;
  revision: string;
}

export interface PersonNew {
  name: string;
  email: string;
  language: string;
  properties: Record<string, string>;
  roles: RoleIn[];
}

export interface PersonRole {
  id: string;
  role: string;
  project: string;
  rows: Rows;
  expires_at: number;
}

export interface Policy {
  pin_min: number;
  lock_after_s: number;
  max_offline_days: number;
  media_network: string;
  max_file_bytes: number;
  min_app: string;
}

export interface ProjectIn {
  name: string;
  description: string;
  colour: string;
  status: string;
  revision: string;
}

export interface ProjectNew {
  name: string;
  description: string;
  colour: string;
}

export interface ProjectOut {
  id: string;
  name: string;
  description: string;
  colour: string;
  status: string;
  created_at: number;
  forms: number;
  submissions: number | null;
  last_at: number | null;
  can: Cap[];
  revision: string;
}

export interface PublicLinkIn {
  name: string;
  settings: LinkSettings;
  revision: string;
}

export interface PublicLinkNew {
  name: string;
  settings: LinkSettings;
}

export interface PublicLinkOut {
  id: string;
  project: string;
  form: string;
  name: string;
  settings: LinkSettings;
  status: string;
  blocked: string;
  url: string;
  records: number;
  last_record_at: number;
  people: number;
  answered: number;
  created_at: number;
  created_by_name: string;
  revoked_at: number;
  revision: string;
}

export interface PublicLinkPeople {
  people: PublicLinkPerson[];
  next: string;
}

export interface PublicLinkPeopleMade {
  made: number;
  more: boolean;
}

export interface PublicLinkPerson {
  id: string;
  row: string;
  label: string;
  url: string;
  submission: string;
  answered_at: number;
}

export interface PublicLinkStatusIn {
  status: string;
}

export interface PublishIn {
  base: number;
  notes: string;
  accept_warnings: boolean;
  accept_dangers: boolean;
}

export interface QuestionSummary {
  path: string;
  kind: string;
  answered: number;
  empty: number;
  choices: ChoiceCount[];
  other: number;
  numbers: NumberSummary | null;
  first: string;
  last: string;
}

export interface ReceiverOut {
  id: string;
  name: string;
  received_at: number;
  devices: number;
}

export interface RecordBulk {
  changed: number;
  skipped: string[];
}

export interface RecordCommentIn {
  note: string;
}

export interface RecordDecisionIn {
  accept: boolean;
  note?: string;
}

export interface RecordDetail {
  record: RecordOut;
  form: string;
  project: string;
  data: unknown;
  flags: Flag[];
  made_with: RecordDevice;
  files: RecordFile[];
  missing: string[];
  extra: string[];
  revisions: RecordRevision[];
  events: RecordEvent[];
  same_instance: string[];
  link_person: string;
}

export interface RecordDevice {
  model: string;
  os: string;
  app: string;
}

export interface RecordDifference {
  path: string;
  at: string;
  from?: unknown;
  to?: unknown;
}

export interface RecordEvent {
  kind: string;
  account: string;
  name: string;
  data: unknown;
  at: number;
}

export interface RecordFile {
  name: string;
  type: string;
  size: number;
}

export interface RecordFilter {
  all?: RecordFilter[];
  any?: RecordFilter[];
  field?: string;
  op?: string;
  value?: string;
  values?: string[];
}

export interface RecordForm {
  languages: string[];
  default_language: string;
  fields: Field[];
  versions: RecordVersion[];
  plain: Record<string, string[]>;
}

export interface RecordIDsIn {
  ids: string[];
}

export interface RecordKept {
  list: string;
  name: string;
  row: string;
  label: string;
  property: string;
  from: string;
  to: string;
}

export interface RecordOut {
  id: string;
  title: string;
  instance: string;
  revision: number;
  version: string;
  account: string;
  collector: string;
  device: string;
  link: string;
  link_name: string;
  source: string;
  review: string;
  quarantine: string;
  conflict: boolean;
  sealed: boolean;
  files: number;
  files_missing: number;
  completed_at: number;
  received_at: number;
  updated_at: number;
  deleted_at: number;
  values: Record<string, unknown>;
}

export interface RecordPage {
  rows: RecordOut[];
  cursor: string;
  total: number;
  more: boolean;
}

export interface RecordPoint {
  id: string;
  title: string;
  review: string;
  lat: number;
  lon: number;
}

export interface RecordPoints {
  points: RecordPoint[];
  more: boolean;
}

export interface RecordPointsIn {
  records: RecordSelection;
  question: string;
}

export interface RecordQueryIn {
  records: RecordSelection;
  sort?: string;
  desc?: boolean;
  cursor?: string;
  limit?: number;
  fields?: string[];
  count?: boolean;
}

export interface RecordReviewIn {
  revision: number;
  state: string;
  note?: string;
}

export interface RecordReviewsIn {
  ids: string[];
  state: string;
  note?: string;
}

export interface RecordRevision {
  revision: number;
  base: number;
  instance: string;
  version: string;
  source: string;
  account: string;
  name: string;
  note: string;
  conflict: boolean;
  at: number;
  differences: RecordDifference[];
  more: boolean;
  kept: RecordKept[];
}

export interface RecordRevisionData {
  revision: number;
  instance: string;
  version: string;
  data: unknown;
}

export interface RecordSelection {
  where?: RecordFilter | null;
  search?: string;
  quarantined?: string;
  deleted?: string;
}

export interface RecordSettleIn {
  revision: number;
  newest: number;
}

export interface RecordSummary {
  total: number;
  quarantined: number;
  conflicts: number;
  days: DayCount[];
  reviews: Record<string, number>;
  collectors: CollectorCount[];
  questions: QuestionSummary[];
}

export interface RecordSummaryIn {
  records: RecordSelection;
  questions?: string[];
  time_zone?: string;
  by_completion?: boolean;
}

export interface RecordVersion {
  id: string;
  name: string;
}

export interface RecoveryCodes {
  codes: string[];
}

export interface RoleIn {
  role: string;
  rows: Rows;
  expires_at?: number;
}

export interface RoleOut {
  id: string;
  scope: string;
  name: string;
  description: string;
  can: Cap[];
  builtin: boolean;
  revision: string;
}

export interface RoleSave {
  scope: string;
  name: string;
  description: string;
  can: Cap[];
  revision?: string;
}

export interface RolesOut {
  roles: RoleOut[];
  catalogue: Info[];
}

export interface Rows {
  kind: string;
  field?: string;
  property?: string;
}

export interface Schema {
  id: string;
  version: string;
  title: string;
  languages: string[];
  default_language: string;
  fields: Field[];
  files: string[];
  entities: EntityRule[];
  encryption_key?: string;
  sending: Sending;
}

export interface SecondStepStart {
  secret: string;
  uri: string;
}

export interface Sending {
  url?: string;
  auto_send?: string;
  auto_delete?: string;
  editable?: boolean;
}

export interface ServerOut {
  version: string;
  system: string;
  started: number;
  address: string;
  database: string;
  database_bytes: number;
  files: number;
  file_bytes: number;
  free: number | null;
  keep_free: number;
  full: boolean;
  arriving: number;
  arriving_since: number;
  chores: Chore[];
  clock: ClockOut;
  certificate: CertificateOut | null;
  office: OfficeOut | null;
}

export interface SessionOut {
  id: string;
  current: boolean;
  created_at: number;
  last_seen_at: number;
  ip: string;
  user_agent: string;
}

export interface Settings {
  name: string;
  url: string;
  languages: string[];
  second_step: string;
  session_idle_minutes: number;
  session_hours: number;
  live_names: string;
  live_names_fixed: boolean;
  policy: Policy;
  outside: Outside;
  revision: string;
}

export interface SetupIn {
  code: string;
  organisation: string;
  name: string;
  email: string;
  password: string;
  language: string;
}

export interface Status {
  name: string;
  version: string;
  setup_needed: boolean;
  languages: string[];
  mail: boolean;
}

export interface SurveyAppMade {
  survey_app: SurveyAppOut;
  server: string;
  username: string;
  password: string;
  setup: string;
}

export interface SurveyAppNew {
  person: string;
  name: string;
  expires_at?: number;
}

export interface SurveyAppOut {
  id: string;
  person: string;
  person_name: string;
  name: string;
  username: string;
  app: string;
  phone: string;
  created_at: number;
  last_used_at: number;
  expires_at: number;
  revoked_at: number;
}

export interface SurveyAppPage {
  on: boolean;
  survey_apps: SurveyAppOut[];
  before: string;
}

export interface TokenIn {
  token: string;
}

export interface WaitingOut {
  kind: string;
  project: string;
  id: string;
  name: string;
  count: number;
}

export interface Routes {
  'DELETE /api/v1/backups/{name}': { in: void; out: void };
  'DELETE /api/v1/devices/{device}': { in: void; out: void };
  'DELETE /api/v1/forms/{form}': { in: void; out: void };
  'DELETE /api/v1/forms/{form}/draft': { in: void; out: void };
  'DELETE /api/v1/hooks/{hook}': { in: void; out: void };
  'DELETE /api/v1/keys/{key}': { in: void; out: void };
  'DELETE /api/v1/lists/{list}': { in: void; out: void };
  'DELETE /api/v1/lists/{list}/held/{held}': { in: void; out: void };
  'DELETE /api/v1/lists/{list}/properties/{property}': { in: void; out: void };
  'DELETE /api/v1/lists/{list}/rows/{row}': { in: void; out: void };
  'DELETE /api/v1/live/{session}': { in: void; out: void };
  'DELETE /api/v1/live/{session}/interactions/{interaction}': { in: void; out: void };
  'DELETE /api/v1/live/{session}/shares/{share}': { in: void; out: void };
  'DELETE /api/v1/me/devices/{device}': { in: void; out: void };
  'DELETE /api/v1/me/second-step': { in: void; out: void };
  'DELETE /api/v1/me/sessions/{session}': { in: void; out: void };
  'DELETE /api/v1/people/{person}/roles/{grant}': { in: void; out: void };
  'DELETE /api/v1/people/{person}/second-step': { in: void; out: void };
  'DELETE /api/v1/projects/{project}/devices/{device}': { in: void; out: void };
  'DELETE /api/v1/projects/{project}/messages/{message}': { in: void; out: void };
  'DELETE /api/v1/projects/{project}/team/{person}/roles/{grant}': { in: void; out: void };
  'DELETE /api/v1/roles/{role}': { in: void; out: void };
  'DELETE /api/v1/settings/mail': { in: void; out: void };
  'DELETE /api/v1/survey-apps/{app}': { in: void; out: void };
  'GET /api/v1/audit': { in: void; out: AuditPage };
  'GET /api/v1/backups': { in: void; out: BackupsOut };
  'GET /api/v1/devices': { in: void; out: DevicePage };
  'GET /api/v1/devices/{device}': { in: void; out: DeviceOut };
  'GET /api/v1/forms/{form}': { in: void; out: FormOut };
  'GET /api/v1/forms/{form}/draft': { in: void; out: FormDraftOut };
  'GET /api/v1/forms/{form}/links': { in: void; out: PublicLinkOut[] };
  'GET /api/v1/forms/{form}/people': { in: void; out: FormPeopleOut };
  'GET /api/v1/forms/{form}/submissions/fields': { in: void; out: RecordForm };
  'GET /api/v1/forms/{form}/versions': { in: void; out: FormVersionOut[] };
  'GET /api/v1/forms/{form}/versions/{version}': { in: void; out: FormVersionDetail };
  'GET /api/v1/hooks/{hook}': { in: void; out: HookOut };
  'GET /api/v1/hooks/{hook}/messages': { in: void; out: HookMessages };
  'GET /api/v1/keys': { in: void; out: KeysOut };
  'GET /api/v1/links/{link}': { in: void; out: PublicLinkOut };
  'GET /api/v1/links/{link}/people': { in: void; out: PublicLinkPeople };
  'GET /api/v1/lists/{list}': { in: void; out: ListOut };
  'GET /api/v1/lists/{list}/held': { in: void; out: ListHeldPage };
  'GET /api/v1/lists/{list}/rows': { in: void; out: ListRows };
  'GET /api/v1/lists/{list}/rows/{row}': { in: void; out: ListRow };
  'GET /api/v1/lists/{list}/rows/{row}/history': { in: void; out: ListRowHistory };
  'GET /api/v1/live/{session}': { in: void; out: LiveDetail };
  'GET /api/v1/live/{session}/changes': { in: void; out: LiveState };
  'GET /api/v1/live/{session}/figures': { in: void; out: LiveFigures };
  'GET /api/v1/live/{session}/interactions/{interaction}/items': { in: void; out: LiveList };
  'GET /api/v1/live/{session}/shares': { in: void; out: LiveShares };
  'GET /api/v1/live/{session}/state': { in: void; out: LiveState };
  'GET /api/v1/me': { in: void; out: Me };
  'GET /api/v1/me/devices': { in: void; out: DeviceOut[] };
  'GET /api/v1/me/sessions': { in: void; out: SessionOut[] };
  'GET /api/v1/people': { in: void; out: Person[] };
  'GET /api/v1/people/{person}': { in: void; out: Person };
  'GET /api/v1/people/{person}/keys': { in: void; out: KeysOut };
  'GET /api/v1/projects': { in: void; out: ProjectOut[] };
  'GET /api/v1/projects/{project}': { in: void; out: ProjectOut };
  'GET /api/v1/projects/{project}/devices': { in: void; out: DevicePage };
  'GET /api/v1/projects/{project}/devices/{device}': { in: void; out: DeviceOut };
  'GET /api/v1/projects/{project}/forms': { in: void; out: FormOut[] };
  'GET /api/v1/projects/{project}/hooks': { in: void; out: HooksOut };
  'GET /api/v1/projects/{project}/list-names': { in: void; out: ListName[] };
  'GET /api/v1/projects/{project}/lists': { in: void; out: ListOut[] };
  'GET /api/v1/projects/{project}/live': { in: void; out: LivePage };
  'GET /api/v1/projects/{project}/messages': { in: void; out: MessagePage };
  'GET /api/v1/projects/{project}/messages/{message}': { in: void; out: MessageDetail };
  'GET /api/v1/projects/{project}/survey-apps': { in: void; out: SurveyAppPage };
  'GET /api/v1/projects/{project}/team': { in: void; out: Person[] };
  'GET /api/v1/roles': { in: void; out: RolesOut };
  'GET /api/v1/server': { in: void; out: ServerOut };
  'GET /api/v1/settings': { in: void; out: Settings };
  'GET /api/v1/settings/mail': { in: void; out: MailOut };
  'GET /api/v1/status': { in: void; out: Status };
  'GET /api/v1/submissions/{submission}': { in: void; out: RecordDetail };
  'GET /api/v1/submissions/{submission}/revisions/{revision}': { in: void; out: RecordRevisionData };
  'GET /api/v1/waiting': { in: void; out: WaitingOut[] };
  'PATCH /api/v1/lists/{list}/rows/{row}': { in: ListRowIn; out: ListRow };
  'PATCH /api/v1/me': { in: MeIn; out: Me };
  'POST /api/v1/audit/check': { in: void; out: AuditCheck };
  'POST /api/v1/backups': { in: void; out: void };
  'POST /api/v1/backups/code': { in: void; out: BackupCode };
  'POST /api/v1/backups/code/kept': { in: BackupCodeKept; out: void };
  'POST /api/v1/backups/key': { in: BackupKeyIn; out: void };
  'POST /api/v1/devices/{device}/commands': { in: CommandIn; out: DeviceCommand };
  'POST /api/v1/forgotten': { in: ForgottenIn; out: void };
  'POST /api/v1/forms/{form}/exports': { in: ExportIn; out: ExportOut };
  'POST /api/v1/forms/{form}/links': { in: PublicLinkNew; out: PublicLinkOut };
  'POST /api/v1/forms/{form}/publish': { in: PublishIn; out: FormOut };
  'POST /api/v1/forms/{form}/submissions/delete': { in: RecordIDsIn; out: RecordBulk };
  'POST /api/v1/forms/{form}/submissions/points': { in: RecordPointsIn; out: RecordPoints };
  'POST /api/v1/forms/{form}/submissions/purge': { in: RecordIDsIn; out: RecordBulk };
  'POST /api/v1/forms/{form}/submissions/query': { in: RecordQueryIn; out: RecordPage };
  'POST /api/v1/forms/{form}/submissions/restore': { in: RecordIDsIn; out: RecordBulk };
  'POST /api/v1/forms/{form}/submissions/review': { in: RecordReviewsIn; out: RecordBulk };
  'POST /api/v1/forms/{form}/submissions/summary': { in: RecordSummaryIn; out: RecordSummary };
  'POST /api/v1/hooks/{hook}/messages/again': { in: void; out: HookAgain };
  'POST /api/v1/hooks/{hook}/messages/{message}/again': { in: void; out: HookAgain };
  'POST /api/v1/hooks/{hook}/pause': { in: void; out: HookOut };
  'POST /api/v1/hooks/{hook}/resume': { in: void; out: HookOut };
  'POST /api/v1/hooks/{hook}/secret': { in: void; out: HookSecret };
  'POST /api/v1/hooks/{hook}/test': { in: void; out: HookMessage };
  'POST /api/v1/invitation': { in: TokenIn; out: InvitationOut };
  'POST /api/v1/invitation/accept': { in: AcceptIn; out: Me };
  'POST /api/v1/keys': { in: KeyNew; out: KeyMade };
  'POST /api/v1/links/{link}/people': { in: void; out: PublicLinkPeopleMade };
  'POST /api/v1/links/{link}/people/{person}/again': { in: void; out: void };
  'POST /api/v1/links/{link}/people/{person}/renew': { in: void; out: void };
  'POST /api/v1/links/{link}/status': { in: PublicLinkStatusIn; out: PublicLinkOut };
  'POST /api/v1/lists/{list}/assign': { in: ListAssignIn; out: ListAssignOut };
  'POST /api/v1/lists/{list}/held/{held}/apply': { in: ListHeldIn; out: ListRow };
  'POST /api/v1/lists/{list}/import': { in: void; out: ListImportOut };
  'POST /api/v1/lists/{list}/properties': { in: ListPropertiesIn; out: ListOut };
  'POST /api/v1/lists/{list}/rows': { in: ListRowNew; out: ListRow };
  'POST /api/v1/lists/{list}/rows/{row}/restore': { in: void; out: ListRow };
  'POST /api/v1/lists/{list}/rows/{row}/settle': { in: ListRowIn; out: ListRow };
  'POST /api/v1/live/{session}/control': { in: LiveControl; out: void };
  'POST /api/v1/live/{session}/copy': { in: LiveCopyIn; out: LiveDetail };
  'POST /api/v1/live/{session}/interactions': { in: LiveDraft; out: LiveMade };
  'POST /api/v1/live/{session}/interactions/{interaction}/clear': { in: void; out: void };
  'POST /api/v1/live/{session}/items': { in: LiveItemsDo; out: LiveItemsDone };
  'POST /api/v1/live/{session}/items/{item}/reply': { in: LiveReplyIn; out: void };
  'POST /api/v1/live/{session}/screen': { in: void; out: LiveMade };
  'POST /api/v1/live/{session}/shares': { in: LiveNewShare; out: LiveShareMade };
  'POST /api/v1/live/{session}/words': { in: LiveWordIn; out: void };
  'POST /api/v1/login': { in: LoginIn; out: Me };
  'POST /api/v1/logout': { in: void; out: void };
  'POST /api/v1/me/confirm': { in: ConfirmIn; out: void };
  'POST /api/v1/me/enrolment': { in: EnrolIn; out: EnrolOut };
  'POST /api/v1/me/password': { in: PasswordIn; out: void };
  'POST /api/v1/me/second-step': { in: void; out: SecondStepStart };
  'POST /api/v1/me/second-step/confirm': { in: CodeIn; out: RecoveryCodes };
  'POST /api/v1/people': { in: PersonNew; out: Person };
  'POST /api/v1/people/{person}/enrolment': { in: EnrolIn; out: EnrolOut };
  'POST /api/v1/people/{person}/link': { in: LinkIn; out: LinkOut };
  'POST /api/v1/people/{person}/link/mail': { in: TokenIn; out: MailedOut };
  'POST /api/v1/people/{person}/roles': { in: RoleIn; out: Person };
  'POST /api/v1/projects': { in: ProjectNew; out: ProjectOut };
  'POST /api/v1/projects/{project}/devices/{device}/commands': { in: CommandIn; out: DeviceCommand };
  'POST /api/v1/projects/{project}/forms': { in: FormNew; out: FormOut };
  'POST /api/v1/projects/{project}/hooks': { in: HookNew; out: HookMade };
  'POST /api/v1/projects/{project}/lists': { in: ListNew; out: ListOut };
  'POST /api/v1/projects/{project}/live': { in: LiveSettings; out: LiveDetail };
  'POST /api/v1/projects/{project}/messages': { in: MessageNew; out: MessageOut };
  'POST /api/v1/projects/{project}/survey-apps': { in: SurveyAppNew; out: SurveyAppMade };
  'POST /api/v1/projects/{project}/team': { in: PersonNew; out: Person };
  'POST /api/v1/projects/{project}/team/{person}/enrolment': { in: EnrolIn; out: EnrolOut };
  'POST /api/v1/projects/{project}/team/{person}/link': { in: LinkIn; out: LinkOut };
  'POST /api/v1/projects/{project}/team/{person}/link/mail': { in: TokenIn; out: MailedOut };
  'POST /api/v1/projects/{project}/team/{person}/roles': { in: RoleIn; out: Person };
  'POST /api/v1/roles': { in: RoleSave; out: RoleOut };
  'POST /api/v1/settings/mail/trial': { in: void; out: MailedOut };
  'POST /api/v1/setup': { in: SetupIn; out: Me };
  'POST /api/v1/submissions/{submission}/comments': { in: RecordCommentIn; out: void };
  'POST /api/v1/submissions/{submission}/decision': { in: RecordDecisionIn; out: void };
  'POST /api/v1/submissions/{submission}/review': { in: RecordReviewIn; out: void };
  'POST /api/v1/submissions/{submission}/settle': { in: RecordSettleIn; out: void };
  'PUT /api/v1/backups/settings': { in: BackupSettingsIn; out: BackupsOut };
  'PUT /api/v1/forms/{form}': { in: FormIn; out: FormOut };
  'PUT /api/v1/forms/{form}/draft': { in: FormDraftIn; out: FormDraftOut };
  'PUT /api/v1/forms/{form}/encryption': { in: FormEncryptionIn; out: FormOut };
  'PUT /api/v1/forms/{form}/people': { in: FormPeopleIn; out: FormPeopleOut };
  'PUT /api/v1/hooks/{hook}': { in: HookIn; out: HookOut };
  'PUT /api/v1/links/{link}': { in: PublicLinkIn; out: PublicLinkOut };
  'PUT /api/v1/lists/{list}': { in: ListIn; out: ListOut };
  'PUT /api/v1/live/{session}': { in: LiveIn; out: LiveDetail };
  'PUT /api/v1/live/{session}/interactions/{interaction}': { in: LiveInteractionIn; out: void };
  'PUT /api/v1/live/{session}/order': { in: LiveOrderIn; out: void };
  'PUT /api/v1/people/{person}': { in: PersonIn; out: Person };
  'PUT /api/v1/projects/{project}': { in: ProjectIn; out: ProjectOut };
  'PUT /api/v1/roles/{role}': { in: RoleSave; out: RoleOut };
  'PUT /api/v1/settings': { in: Settings; out: Settings };
  'PUT /api/v1/settings/mail': { in: MailIn; out: MailOut };
}
