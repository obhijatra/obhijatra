// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom
import { nextTick, reactive, ref, watch } from 'vue';
import { afterEach, beforeAll, expect, test, vi } from 'vitest';
import { ApiError } from '@/lib/api/client';
import { common, startStrings } from '@/lib/i18n';
import { errors, errorText } from '@/lib/i18n/errors';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import Combobox from '@/ui/Combobox.vue';
import DataTable from '@/ui/DataTable.vue';
import DateField from '@/ui/DateField.vue';
import { confirm } from '@/ui/dialogs';
import ErrorSummary from '@/ui/ErrorSummary.vue';
import FileDrop from '@/ui/FileDrop.vue';
import PageOverlays from '@/ui/PageOverlays.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import SearchField from '@/ui/SearchField.vue';
import Select from '@/ui/Select.vue';
import { closeSnack, showSnack } from '@/ui/snackbar';
import Tabs from '@/ui/Tabs.vue';
import TextField from '@/ui/TextField.vue';
import { mount, press, type } from './mount';

beforeAll(() => startStrings([common, errors]));

let page: ReturnType<typeof mount> | undefined;
afterEach(() => {
    page?.done();
    page = undefined;
    vi.useRealTimers();
});
const settle = () => new Promise((r) => setTimeout(r));

test('a busy button keeps its place and does nothing', async () => {
    const pressed = vi.fn();
    const props = reactive({ busy: true, onClick: pressed });
    page = mount(Button, props, { default: () => 'Save' });
    const button = page.one<HTMLButtonElement>('button');
    button.click();
    expect(pressed).not.toHaveBeenCalled();
    expect(button.disabled).toBe(false);
    expect(button.getAttribute('aria-busy')).toBe('true');
    props.busy = false;
    await nextTick();
    button.click();
    expect(pressed).toHaveBeenCalledOnce();
});

test('a link goes through the router, but not when it is opened in a new tab', () => {
    const went: string[] = [];
    page = mount(Button, { to: 'forms' }, { default: () => 'Forms' }, went);
    const link = page.one<HTMLAnchorElement>('a');
    expect(link.getAttribute('href')).toBe('/base/forms');
    link.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, ctrlKey: true }));
    expect(went).toEqual([]);
    link.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
    expect(went).toEqual(['forms']);
});

test('a field names its hint and its error, and the summary leads to it', async () => {
    const props = reactive({ id: 'email', label: 'E-mail address', hint: 'Only for signing in', error: '' });
    page = mount(TextField, props);
    const input = page.one<HTMLInputElement>('input');
    const describedBy = () =>
        (input.getAttribute('aria-describedby') ?? '')
            .split(' ')
            .map((id) => document.getElementById(id)?.textContent?.trim())
            .join(' | ');
    expect(page.one<HTMLLabelElement>('label').htmlFor).toBe(input.id);
    expect(describedBy()).toBe('Only for signing in');
    expect(input.getAttribute('aria-invalid')).not.toBe('true');
    props.error = 'This address is not complete.';
    await nextTick();
    expect(input.getAttribute('aria-invalid')).toBe('true');
    expect(describedBy()).toContain('This address is not complete.');

    const summary = mount(ErrorSummary, { problems: [{ field: 'email', text: 'Not complete' }] });
    summary.one('.ui-problems a').click();
    expect(document.activeElement).toBe(input);
    summary.done();
});

test('choices keep their type: a number stays a number', async () => {
    const got: unknown[] = [];
    const options = [
        { value: 1, label: 'One' },
        { value: 2, label: 'Two' },
    ];
    page = mount(Select, { label: 'Number', options, 'onUpdate:modelValue': (v: unknown) => got.push(v) });
    const select = page.one<HTMLSelectElement>('select');
    select.selectedIndex = 1;
    select.dispatchEvent(new Event('change'));
    page.done();
    page = mount(RadioGroup, {
        label: 'Used',
        options: [
            { value: true, label: 'Yes' },
            { value: false, label: 'No' },
        ],
        'onUpdate:modelValue': (v: unknown) => got.push(v),
    });
    page.all<HTMLInputElement>('input')[1]!.click();
    expect(got).toEqual([2, false]);
});

test('a checkbox for several things shows when only some are chosen', () => {
    page = mount(Checkbox, { label: 'All unions', some: true, modelValue: false });
    expect(page.one<HTMLInputElement>('input').indeterminate).toBe(true);
});

test('searching waits until the person stops typing, and Enter does not wait', async () => {
    vi.useFakeTimers();
    const got = vi.fn();
    page = mount(SearchField, { label: 'Search', modelValue: '', 'onUpdate:modelValue': got });
    const input = page.one<HTMLInputElement>('input');
    await type(input, 'H');
    await type(input, 'HH');
    expect(got).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1000);
    expect(got.mock.calls).toEqual([['HH']]);
    await type(input, 'HH-01');
    await press(input, 'Enter');
    expect(got).toHaveBeenLastCalledWith('HH-01');
});

test('searching counts letters that the keyboard of a phone is still putting together', async () => {
    vi.useFakeTimers();
    const got = vi.fn();
    const model = ref('');
    watch(model, got, { flush: 'sync' });
    page = mount(
        SearchField,
        reactive({
            label: 'Search',
            modelValue: model,
            'onUpdate:modelValue': (v: string) => (model.value = v),
        }),
    );
    const input = page.one<HTMLInputElement>('input');
    for (const part of ['b', 'bi', 'bil']) {
        input.value = part;
        input.dispatchEvent(new InputEvent('input', { isComposing: true }));
    }
    await vi.advanceTimersByTimeAsync(1000);
    expect(model.value).toBe('bil');
    // Leaving the field ends the word. Nothing is new then, so what was found stays where it is.
    input.dispatchEvent(new CompositionEvent('compositionend', { data: 'bil' }));
    input.dispatchEvent(new Event('change'));
    await vi.advanceTimersByTimeAsync(1000);
    expect(got).toHaveBeenCalledOnce();
});

test('10,000 choices are searched but only a screenful is drawn', async () => {
    const options = Array.from({ length: 10_000 }, (_, i) => ({ value: i, label: `Village ${i}` }));
    const model = ref<number | null>(null);
    const props = reactive({
        label: 'Village',
        options,
        modelValue: model,
        'onUpdate:modelValue': (v: number | null) => (model.value = v),
    });
    page = mount(Combobox, props);
    const input = page.one<HTMLInputElement>('input');
    input.click();
    await settle();
    expect(page.all('[role=option]').length).toBeLessThan(40);
    expect(page.one('[role=option]').getAttribute('aria-setsize')).toBe('10000');
    await type(input, '9999');
    await settle();
    expect(page.all('[role=option]')).toHaveLength(1);
    await press(input, 'Enter');
    expect(model.value).toBe(9999);
    expect(input.value).toBe('Village 9999');
    expect(page.all('[role=listbox]')).toHaveLength(0);
});

test('a typed date is read, and said back in words', async () => {
    const got: unknown[] = [];
    const props = {
        label: 'Day',
        min: '2026-01-01',
        max: '2026-12-31',
        'onUpdate:modelValue': (v: unknown) => got.push(v),
    };
    page = mount(DateField, props);
    const input = page.one<HTMLInputElement>('input');
    const enter = async (text: string) => {
        await type(input, text);
        input.dispatchEvent(new Event('change'));
        await nextTick();
        return page!.all('.ui-field-error').map((e) => e.textContent?.trim())[0];
    };
    expect(await enter('5/3/26')).toBeUndefined();
    expect(got.at(-1)).toBe('2026-03-05');
    expect(input.value).toBe('5 March 2026');
    expect(await enter('5/3/2027')).toContain('31 December 2026');
    expect(got.at(-1)).toBeNull();
    expect(await enter('soon')).toContain(common('date_unclear'));
    expect(input.value).toBe('soon');
});

test('a day is judged again when its limit moves, and a limit that goes away does no harm', async () => {
    const got: unknown[] = [];
    const props = reactive<Record<string, unknown>>({
        label: 'From',
        max: '2027-01-05',
        'onUpdate:modelValue': (v: unknown) => got.push(v),
    });
    page = mount(DateField, props);
    const input = page.one<HTMLInputElement>('input');
    const wrong = () => page!.all('.ui-field-error').map((e) => e.textContent?.trim())[0];
    const late = async () => {
        props.max = '2027-01-05';
        await type(input, '10/1/2027');
        input.dispatchEvent(new Event('change'));
        await nextTick();
        expect(wrong()).toContain('5 January 2027');
        // So whoever sends the form knows that what stands here is no day.
        expect([got.at(-1) ?? null, input.validity.customError]).toEqual([null, true]);
    };
    await late();
    props.max = '2027-01-15';
    await nextTick();
    expect([wrong(), got.at(-1), input.validity.customError]).toEqual([undefined, '2027-01-10', false]);
    await late();
    props.max = undefined;
    await nextTick();
    expect([wrong(), got.at(-1), page.all('input').length]).toEqual([undefined, '2027-01-10', 1]);
});

test('files of the wrong kind or size are refused in words', async () => {
    const got = vi.fn();
    page = mount(FileDrop, { label: 'Form', accept: '.xlsx', maxBytes: 1000, onFiles: got });
    const drop = async (file: File) => {
        const event = new Event('drop', { bubbles: true, cancelable: true });
        Object.assign(event, { dataTransfer: { files: [file] } });
        page!.one('.ui-drop').dispatchEvent(event);
        await nextTick();
        return page!.all('.ui-field-error').map((e) => e.textContent?.trim())[0];
    };
    expect(await drop(new File(['x'], 'photo.png'))).toContain('photo.png');
    expect(await drop(new File(['x'.repeat(2000)], 'big.xlsx'))).toContain('big.xlsx');
    expect(got).not.toHaveBeenCalled();
    expect(await drop(new File(['x'], 'survey.XLSX'))).toBeUndefined();
    expect(got).toHaveBeenCalledOnce();
});

test('arrow keys move between tabs and wrap round', async () => {
    const tab = ref('a');
    const props = reactive({
        label: 'Parts',
        tabs: ['a', 'b', 'c'].map((id) => ({ id, label: id })),
        modelValue: tab,
        'onUpdate:modelValue': (v: string) => (tab.value = v),
    });
    page = mount(Tabs, props, { a: () => 'first', c: () => 'last' });
    await press(page.one('[role=tab]'), 'ArrowLeft');
    await nextTick();
    expect(tab.value).toBe('c');
    expect(page.one('[role=tabpanel]').textContent).toBe('last');
    expect(document.activeElement?.textContent).toBe('c');
});

interface Row {
    id: string;
    n: number | null;
}
const rows: Row[] = [
    { id: 'HH-10', n: 5 },
    { id: 'HH-9', n: null },
    { id: 'HH-1', n: 12 },
];
const columns = [
    { key: 'id', label: 'Record', value: (r: Row) => r.id, sortable: true },
    { key: 'n', label: 'Members', value: (r: Row) => r.n, number: true, sortable: true },
];

test('a table sorts numbers as numbers, names as people count, and empty cells last', async () => {
    page = mount(DataTable, {
        label: 'Records',
        columns,
        list: { rows },
        rowId: (r: Row) => r.id,
        sortHere: true,
    });
    const first = () => page!.all('tbody th').map((c) => c.textContent?.trim());
    const [record, members] = page.all<HTMLButtonElement>('thead button');
    record!.click();
    await nextTick();
    expect(first()).toEqual(['HH-1', 'HH-9', 'HH-10']);
    members!.click();
    await nextTick();
    expect(first()).toEqual(['HH-10', 'HH-1', 'HH-9']);
    members!.click();
    await nextTick();
    expect(first()).toEqual(['HH-1', 'HH-10', 'HH-9']);
    expect(page.all('thead th')[1]!.getAttribute('aria-sort')).toBe('descending');
});

test('Shift chooses everything between two rows', async () => {
    const selected = ref<ReadonlySet<string>>(new Set());
    const many = Array.from({ length: 6 }, (_, i) => ({ id: `HH-${i}`, n: i }));
    const props = reactive({
        label: 'Records',
        columns,
        list: { rows: many, total: 40, hasMore: true },
        rowId: (r: Row) => r.id,
        selectable: true,
        selected,
        'onUpdate:selected': (s: ReadonlySet<string>) => (selected.value = s),
    });
    page = mount(DataTable, props);
    const boxes = page.all<HTMLInputElement>('tbody input[type=checkbox]');
    const click = async (at: number, shiftKey = false) => {
        boxes[at]!.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, shiftKey }));
        await nextTick();
    };
    await click(1);
    await click(4, true);
    expect([...selected.value].sort()).toEqual(['HH-1', 'HH-2', 'HH-3', 'HH-4']);
    expect(page.one<HTMLInputElement>('thead input').indeterminate).toBe(true);
    expect(page.one('.ui-table-foot').textContent).toContain('40');
});

test('a question waits for its work, says what went wrong and can be tried again', async () => {
    page = mount(PageOverlays);
    let fail = true;
    const answered = vi.fn();
    void confirm({
        title: 'Delete the form?',
        confirm: 'Delete',
        type: 'Water',
        work: () => (fail ? Promise.reject(new ApiError(0, 'no_connection')) : Promise.resolve()),
    }).then(answered);
    await settle();
    const send = async () => {
        page!.one('dialog form').dispatchEvent(new Event('submit', { cancelable: true }));
        await settle();
    };
    await send();
    expect(page.one('.ui-field-error').textContent).toContain(common('type_mismatch'));
    await type(page.one<HTMLInputElement>('dialog input'), 'Water');
    await send();
    expect(page.one('dialog').textContent).toContain(errorText(new ApiError(0, 'no_connection')));
    expect(answered).not.toHaveBeenCalled();
    fail = false;
    await send();
    expect(answered).toHaveBeenCalledWith(true);
    expect(page.all('dialog')).toHaveLength(0);
});

test('a short message goes away; one with a button stays', async () => {
    vi.useFakeTimers();
    page = mount(PageOverlays);
    showSnack('Form saved');
    await nextTick();
    expect(page.one('[role=status]').textContent).toContain('Form saved');
    await vi.advanceTimersByTimeAsync(10_000);
    expect(page.all('.ui-snack')).toHaveLength(0);

    const undo = vi.fn();
    showSnack('Record deleted', { label: 'Undo', run: undo });
    await vi.advanceTimersByTimeAsync(60_000);
    page.one('.ui-snack-action').click();
    await nextTick();
    expect(undo).toHaveBeenCalledOnce();
    expect(page.all('.ui-snack')).toHaveLength(0);
    closeSnack();
});
