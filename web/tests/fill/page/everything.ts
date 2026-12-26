// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** A form with a question of every type and appearance, in two languages. All of it is invented. */

type Words = readonly [english: string, bangla: string];
type Media = Partial<Record<'image' | 'big-image' | 'audio' | 'video', string>>;
interface Options {
    /** Attributes of the control. */
    readonly set?: string;
    /** Attributes of the bind. */
    readonly bind?: string;
    readonly hint?: Words;
    readonly guidance?: Words;
    readonly media?: Media;
    readonly wrong?: Words;
    /** Inside the control: a list of choices. */
    readonly list?: string;
    readonly first?: string;
}

const escape = (text: string) =>
    text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('"', '&quot;');
const texts: string[][] = [[], []];

function say(id: string, words: Words | undefined, media: Media = {}) {
    if (!words) return;
    const more = Object.entries(media)
        .map(([form, name]) => {
            const folder = form.endsWith('image') ? 'images' : form;
            return `<value form="${form}">jr://${folder}/${name}</value>`;
        })
        .join('');
    words.forEach((w, i) => texts[i]!.push(`<text id="${id}"><value>${escape(w)}</value>${more}</text>`));
}

const data: string[] = [];
const binds: string[] = [];

const CONTROLS: Record<string, string> = {
    select1: 'select1',
    select: 'select',
    rank: 'odk:rank',
    range: 'range',
};

/** A question on a screen of its own. `kind` is the type of its bind, or "select1", "rank" and so on. */
function q(name: string, kind: string, appearance: string, label: Words, options: Options = {}): string {
    const path = `/data/${name}`;
    const { set = '', bind = '', hint, guidance, media, wrong, list, first = '' } = options;
    const leaf = name.split('/').at(-1)!;
    if (!name.includes('/')) data.push(`<${leaf}>${first}</${leaf}>`);
    const type = {
        select1: 'string',
        select: 'string',
        rank: 'odk:rank',
        trigger: 'string',
        upload: 'binary',
    }[kind];
    const message = wrong ? ` jr:constraintMsg="jr:itext('${path}:wrong')"` : '';
    binds.push(`<bind nodeset="${path}" type="${type ?? kind.replace('range', 'int')}" ${bind}${message}/>`);
    say(`${path}:label`, label, media);
    say(`${path}:hint`, hint);
    say(`${path}:wrong`, wrong);
    const control = kind.startsWith('range')
        ? 'range'
        : kind === 'upload' || kind === 'trigger'
          ? kind
          : (CONTROLS[kind] ?? 'input');
    const items = list
        ? `<itemset nodeset="instance('${list}')/root/item"><value ref="name"/><label ref="jr:itext(itextId)"/></itemset>`
        : '';
    const more = guidance
        ? guidance.map((w, i) =>
              texts[i]!.push(`<text id="${path}:more"><value form="guidance">${escape(w)}</value></text>`),
          ) && `<hint ref="jr:itext('${path}:more')"/>`
        : hint
          ? `<hint ref="jr:itext('${path}:hint')"/>`
          : '';
    return `<${control} ref="${path}" ${appearance && `appearance="${appearance}"`} ${set}><label ref="jr:itext('${path}:label')"/>${more}${items}</${control}>`;
}

function list(
    id: string,
    items: readonly (readonly [name: string, label: Words, media?: Media, more?: string])[],
): string {
    const rows = items.map(([name, label, media, more = '']) => {
        say(`${id}-${name}`, label, media);
        return `<item><name>${name}</name><itextId>${id}-${name}</itextId>${more}</item>`;
    });
    return `<instance id="${id}"><root>${rows.join('')}</root></instance>`;
}

const LISTS = [
    list('crops', [
        ['rice', ['Rice', 'ধান']],
        ['jute', ['Jute', 'পাট']],
        ['lentil', ['Lentils', 'মসুর ডাল']],
        ['potato', ['Potatoes', 'আলু']],
        ['mustard', ['Mustard', 'সরিষা']],
    ]),
    list('yesno', [
        ['yes', ['Yes', 'হ্যাঁ']],
        ['no', ['No', 'না']],
    ]),
    list('sources', [
        ['tubewell', ['Tube well', 'নলকূপ']],
        ['pond', ['Pond', 'পুকুর']],
        ['river', ['River', 'নদী']],
        ['other', ['Something else', 'অন্য কিছু']],
    ]),
    list('animals', [
        ['cow', ['Cow', 'গরু'], { image: 'cow.png', audio: 'cow.wav' }],
        ['goat', ['Goat', 'ছাগল'], { image: 'goat.png', audio: 'goat.wav' }],
        ['hen', ['Hen', 'মুরগি'], { image: 'hen.png' }],
        ['duck', ['Duck', 'হাঁস'], { image: 'duck.png' }],
    ]),
    list('agree', [
        ['1', ['Do not agree at all', 'একেবারেই একমত নই']],
        ['2', ['Do not agree', 'একমত নই']],
        ['3', ['In between', 'মাঝামাঝি']],
        ['4', ['Agree', 'একমত']],
        ['5', ['Agree fully', 'পুরোপুরি একমত']],
    ]),
    list('often', [
        ['never', ['Never', 'কখনো না']],
        ['some', ['Sometimes', 'মাঝে মাঝে']],
        ['daily', ['Every day', 'প্রতিদিন']],
    ]),
    list('rooms', [
        ['kitchen', ['Kitchen', 'রান্নাঘর']],
        ['yard', ['Yard', 'উঠান']],
        ['shed', ['Cowshed', 'গোয়ালঘর']],
    ]),
    list('wells', [
        ['north', ['North well', 'উত্তরের নলকূপ'], {}, '<geometry>23.7806 90.4074 0 0</geometry>'],
        ['school', ['School well', 'স্কুলের নলকূপ'], {}, '<geometry>23.7791 90.4099 0 0</geometry>'],
        ['market', ['Market well', 'বাজারের নলকূপ'], {}, '<geometry>23.7772 90.4061 0 0</geometry>'],
    ]),
    list(
        'villages',
        Array.from({ length: 3000 }, (_, i) => {
            const n = i + 1;
            const bangla = String(n).replace(/\d/g, (d) => '০১২৩৪৫৬৭৮৯'[Number(d)]!);
            return [`v${n}`, [`Village ${n}`, `গ্রাম ${bangla}`]] as const;
        }),
    ),
];

const DAY: Words = ['Which day was that?', 'সেটি কোন দিন ছিল?'];
const REPEAT = '/data/member';

const BODY = [
    q(
        'welcome',
        'string',
        '',
        [
            '**Welcome.** This form has a question of _every_ type.',
            '**স্বাগতম।** এই ফর্মে _সব_ ধরনের প্রশ্ন আছে।',
        ],
        { bind: 'readonly="true()"', media: { image: 'yard.png', audio: 'question.wav' } },
    ),
    q('name', 'string', '', ['What is your name?', 'আপনার নাম কী?'], {
        bind: 'required="true()"',
        hint: ['As it is spoken', 'যেভাবে ডাকা হয়'],
    }),
    q('story', 'string', 'multiline', ['What happened after the flood?', 'বন্যার পরে কী হয়েছিল?'], {
        guidance: [
            'Write down what the person says, in their own words.',
            'ব্যক্তি যা বলেন, তাঁর নিজের কথায় লিখুন।',
        ],
    }),
    q('short_story', 'string', 'counter', ['Say it in a few words', 'অল্প কথায় বলুন'], {
        bind: 'constraint="string-length(.) &lt; 40"',
        wrong: ['Please keep it shorter than 40 letters.', '৪০ অক্ষরের কম লিখুন।'],
    }),
    q('phone', 'string', 'numbers', ['Phone number', 'ফোন নম্বর'], {
        bind: `constraint="regex(., '^01[0-9]{9}$')"`,
        wrong: [
            'A phone number has 11 digits and begins with 01.',
            'ফোন নম্বরে ১১টি অঙ্ক থাকে এবং 01 দিয়ে শুরু হয়।',
        ],
    }),
    q('pin', 'string', 'masked', ['A secret word', 'একটি গোপন শব্দ']),
    q('age', 'int', '', ['How old are you?', 'আপনার বয়স কত?'], {
        bind: 'constraint=". &gt;= 0 and . &lt; 120"',
        wrong: ['The age must be from 0 to 119.', 'বয়স ০ থেকে ১১৯-এর মধ্যে হতে হবে।'],
    }),
    q('income', 'int', 'thousands-sep', ['What do you earn in a year, in taka?', 'বছরে কত টাকা আয় করেন?']),
    q('weight', 'decimal', '', ['Weight in kilograms', 'ওজন, কিলোগ্রামে']),
    q('direction', 'decimal', 'bearing', ['Which way does the door face?', 'দরজা কোন দিকে মুখ করা?']),
    q('born', 'date', '', ['When were you born?', 'আপনার জন্ম কবে?']),
    q('day_spin', 'date', 'no-calendar', DAY),
    q('month', 'date', 'month-year', ['Which month?', 'কোন মাস?']),
    q('year', 'date', 'year', ['Which year?', 'কোন বছর?']),
    q('day_bangla', 'date', 'bangla', DAY),
    q('day_ethiopian', 'date', 'ethiopian', DAY),
    q('day_coptic', 'date', 'coptic', DAY),
    q('day_islamic', 'date', 'islamic', DAY),
    q('day_persian', 'date', 'persian', DAY),
    q('day_nepali', 'date', 'bikram-sambat', DAY),
    q('day_myanmar', 'date', 'myanmar', DAY),
    q('day_buddhist', 'date', 'buddhist', DAY),
    q('woke', 'time', '', ['When did you get up?', 'কখন ঘুম থেকে উঠেছেন?']),
    q('visit', 'dateTime', '', ['When is the next visit?', 'পরের সাক্ষাৎ কখন?']),
    q('water', 'select1', '', ['Where does your water come from?', 'আপনার পানি কোথা থেকে আসে?'], {
        list: 'sources',
    }),
    q('water_other', 'string', '', ['Where from, then?', 'তাহলে কোথা থেকে?'], {
        bind: `relevant="/data/water = 'other'"`,
    }),
    q('grows', 'select', '', ['Which crops do you grow?', 'আপনি কোন কোন ফসল চাষ করেন?'], {
        list: 'crops',
        hint: ['Choose all that you grow', 'যা যা চাষ করেন সব বেছে নিন'],
    }),
    q('quick', 'select1', 'quick', ['Is there a school nearby?', 'কাছে কি কোনো স্কুল আছে?'], { list: 'yesno' }),
    q('crop_minimal', 'select1', 'minimal', ['Which crop matters most?', 'কোন ফসল সবচেয়ে গুরুত্বপূর্ণ?'], {
        list: 'crops',
    }),
    q('crops_minimal', 'select', 'minimal', ['Which crops failed?', 'কোন কোন ফসল নষ্ট হয়েছে?'], {
        list: 'crops',
    }),
    q('crop_columns', 'select1', 'columns', ['Which crop did you sell?', 'কোন ফসল বিক্রি করেছেন?'], {
        list: 'crops',
    }),
    q('crop_pack', 'select', 'columns-pack', ['Which crops did you store?', 'কোন কোন ফসল জমা রেখেছেন?'], {
        list: 'crops',
    }),
    q('animal', 'select1', '', ['Which animal is yours?', 'কোন পশুটি আপনার?'], { list: 'animals' }),
    q(
        'animal_columns',
        'select',
        'columns-2 no-buttons',
        ['Which animals do you keep?', 'কোন কোন পশু পালন করেন?'],
        { list: 'animals' },
    ),
    q('trust', 'select1', 'likert', ['The road is safe at night', 'রাতে রাস্তাটি নিরাপদ'], { list: 'agree' }),
    `<group appearance="field-list" ref="/data/table"><label ref="jr:itext('table')"/>${
        q('table/head', 'select1', 'label', ['How often?', 'কত ঘন ঘন?'], { list: 'often' }) +
        q('table/fish', 'select1', 'list-nolabel', ['Do you eat fish?', 'মাছ খান?'], {
            list: 'often',
            bind: 'required="true()"',
        }) +
        q('table/milk', 'select1', 'list-nolabel', ['Do you drink milk?', 'দুধ খান?'], { list: 'often' }) +
        q('table/fruit', 'select1', 'list-nolabel', ['Do you eat fruit?', 'ফল খান?'], { list: 'often' })
    }</group>`,
    q('room', 'select1', 'image-map', ['Where is the leak?', 'কোথায় পানি পড়ে?'], {
        list: 'rooms',
        media: { image: 'house.svg' },
    }),
    q('well', 'select1', 'map', ['Which well do you use?', 'কোন নলকূপ ব্যবহার করেন?'], { list: 'wells' }),
    q('village', 'select1', 'autocomplete', ['Which village do you live in?', 'আপনি কোন গ্রামে থাকেন?'], {
        list: 'villages',
    }),
    q('villages', 'select', '', ['Which villages have you visited?', 'কোন কোন গ্রামে গিয়েছেন?'], {
        list: 'villages',
    }),
    q(
        'order',
        'rank',
        '',
        [
            'Put the crops in order, the most important first',
            'ফসলগুলো গুরুত্ব অনুযায়ী সাজান, সবচেয়ে গুরুত্বপূর্ণটি আগে',
        ],
        { list: 'crops' },
    ),
    q('pain', 'range', '', ['How much does it hurt?', 'কতটা ব্যথা করে?'], {
        set: 'start="0" end="10" step="1"',
    }),
    q('depth', 'range', 'vertical', ['How deep is the water?', 'পানি কত গভীর?'], {
        set: 'start="0" end="8" step="1"',
    }),
    q('mood', 'range', 'rating', ['How was your day?', 'আপনার দিন কেমন গেল?'], {
        set: 'start="1" end="5" step="1"',
    }),
    q('hours', 'range', 'picker', ['How many hours did you work?', 'কত ঘণ্টা কাজ করেছেন?'], {
        set: 'start="0" end="12" step="1"',
    }),
    q('hope', 'range', 'no-ticks', ['How hopeful are you?', 'আপনি কতটা আশাবাদী?'], {
        set: 'start="1" end="5" step="1"',
    }),
    q(
        'agreed',
        'trigger',
        '',
        ['I have read this out and the person agrees', 'আমি এটি পড়ে শুনিয়েছি এবং ব্যক্তি রাজি আছেন'],
        { bind: 'required="true()"' },
    ),
    q('house_place', 'geopoint', '', ['Where is the house?', 'বাড়িটি কোথায়?']),
    q('pump_place', 'geopoint', 'placement-map', ['Point to the pump on the map', 'মানচিত্রে পাম্পটি দেখান']),
    q('path', 'geotrace', '', ['Walk along the path', 'পথ ধরে হাঁটুন']),
    q('plot', 'geoshape', '', ['Walk around the field', 'জমির চারপাশে হাঁটুন']),
    q('house_photo', 'upload', '', ['Take a photo of the house', 'বাড়ির একটি ছবি তুলুন'], {
        set: 'mediatype="image/*"',
        bind: 'orx:max-pixels="1024"',
    }),
    q('leak_photo', 'upload', 'annotate', ['Mark the leak on a photo', 'ছবিতে ছিদ্রটি দেখান'], {
        set: 'mediatype="image/*"',
    }),
    q('yard_drawing', 'upload', 'draw', ['Draw the yard', 'উঠানটি আঁকুন'], { set: 'mediatype="image/*"' }),
    q('signature', 'upload', 'signature', ['Please sign here', 'এখানে সই করুন'], {
        set: 'mediatype="image/*"',
    }),
    q('voice', 'upload', '', ['Record the answer', 'উত্তরটি রেকর্ড করুন'], { set: 'mediatype="audio/*"' }),
    q('clip', 'upload', '', ['Film the well', 'নলকূপটির ভিডিও করুন'], { set: 'mediatype="video/*"' }),
    q('paper', 'upload', '', ['Add the letter', 'চিঠিটি যোগ করুন'], { set: 'mediatype="application/pdf"' }),
    q('code', 'barcode', '', ['Scan the card', 'কার্ডটি স্ক্যান করুন']),
    q('next_age', 'int', '', ['Your age next year', 'আগামী বছর আপনার বয়স'], {
        bind: 'calculate="/data/age + 1" readonly="true()"',
    }),
    `<group ref="${REPEAT}"><label ref="jr:itext('member')"/><repeat nodeset="${REPEAT}">${
        q('member/member_name', 'string', '', ['What is this person called?', 'এই ব্যক্তির নাম কী?'], {
            bind: 'required="true()"',
        }) +
        q('member/works', 'select1', '', ['Does this person work?', 'এই ব্যক্তি কি কাজ করেন?'], {
            list: 'yesno',
        })
    }</repeat></group>`,
    `<group appearance="field-list" ref="/data/home"><label ref="jr:itext('home')"/>${
        q('home/roof', 'string', '', ['What is the roof made of?', 'চাল কী দিয়ে তৈরি?'], {
            bind: 'required="true()"',
        }) +
        q('home/rooms', 'int', '', ['How many rooms are there?', 'কতটি ঘর আছে?'], {
            bind: 'constraint=". &gt; 0"',
        }) +
        q('home/lamp', 'select1', 'horizontal', ['Is there electricity?', 'বিদ্যুৎ আছে?'], { list: 'yesno' })
    }</group>`,
].join('');

say('table', ['Food', 'খাবার']);
say('member', ['Household member', 'পরিবারের সদস্য']);
say('home', ['Your home', 'আপনার বাড়ি']);

data.push(
    '<table><head/><fish/><milk/><fruit/></table>',
    '<member jr:template=""><member_name/><works/></member>',
    '<home><roof/><rooms/><lamp/></home>',
);

export const EVERYTHING = `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:jr="http://openrosa.org/javarosa" xmlns:odk="http://www.opendatakit.org/xforms" xmlns:orx="http://openrosa.org/xforms">
<h:head><h:title>Every question type</h:title><model>
<itext><translation lang="English (en)">${texts[0]!.join('')}</translation><translation lang="বাংলা (bn)">${texts[1]!.join('')}</translation></itext>
<instance><data id="everything" version="1">${data.join('')}<meta><instanceID/></meta></data></instance>${LISTS.join('')}
${binds.join('')}<bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
</model></h:head><h:body>${BODY}</h:body></h:html>`;
