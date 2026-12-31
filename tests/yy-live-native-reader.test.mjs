import assert from 'node:assert/strict';
import test from 'node:test';
import { EventEmitter } from '../src/lib/eventemitter.js';
import { event_types } from '../src/scripts/events.js';
import { startYyNativeReader } from '../src/tauri/main/services/yy-live/native-reader.js';

if (typeof globalThis.localStorage === 'undefined') {
    globalThis.localStorage = { getItem() { return null; } };
}

function characterState(messages, avatar = '角色甲.png', chat = '会话甲') {
    return {
        selectedGroup: null,
        groups: [],
        thisChid: 0,
        characters: [{ avatar, chat }],
        chat: messages,
    };
}

function message(fields) {
    return {
        name: '甲',
        mes: '',
        ...fields,
    };
}

async function until(predicate) {
    for (let attempt = 0; attempt < 30; attempt++) {
        if (predicate()) {
            return;
        }
        await Promise.resolve();
    }
    assert.fail('projection did not settle');
}

function harness(state, { platform = 'macos', enabled = true, publish = async () => true } = {}) {
    const eventSource = new EventEmitter();
    const calls = [];
    let current = state;
    const reader = startYyNativeReader({
        platform,
        eventSource,
        readSession: () => current,
        invoke: async (command, args) => {
            calls.push({ command, projection: args?.projection });
            if (command === 'yy_native_reader_enabled') {
                if (enabled instanceof Error) {
                    throw enabled;
                }
                return enabled;
            }
            return publish(args?.projection, calls);
        },
    });
    return {
        calls,
        eventSource,
        reader,
        setState(next) {
            current = next;
        },
    };
}

function projections(calls) {
    return calls.filter(call => call.command === 'yy_publish_projection').map(call => call.projection);
}

test('non-macos does not query or listen', async () => {
    const { calls, eventSource, reader } = harness(characterState([]), { platform: 'windows' });
    assert.equal(await reader, false);
    assert.equal(calls.length, 0);
    eventSource.emit(event_types.CHAT_CHANGED);
    await Promise.resolve();
    assert.equal(calls.length, 0);
});

test('disabled or failing command does not subscribe', async () => {
    const disabled = harness(characterState([message({ mes: '一句' })]), { enabled: false });
    assert.equal(await disabled.reader, false);
    assert.deepEqual(disabled.calls.map(call => call.command), ['yy_native_reader_enabled']);

    const broken = harness(characterState([]), { enabled: new Error('missing') });
    assert.equal(await broken.reader, false);
    assert.equal(broken.calls.length, 1);
});

test('publishes the absolute tail window and declared fields only', async () => {
    const messages = Array.from({ length: 52 }, (_, index) => message({
        name: index % 2 === 0 ? '甲' : '乙',
        mes: `m${index}`,
        is_user: index % 2 === 0,
        extra: { reasoning: 'hidden-reasoning', bias: 'hidden-bias', display_text: '' },
    }));
    messages[2].is_user = false;
    messages[2].is_system = true;
    messages[3].is_user = false;
    messages[3].role = 'tool';
    messages[4].extra.display_text = '显示文本';
    const { calls, reader } = harness(characterState(messages));
    assert.equal(await reader, true);
    await until(() => projections(calls).length === 1);
    const projection = projections(calls)[0];
    assert.deepEqual(Object.keys(projection), ['target', 'total', 'rows']);
    assert.deepEqual(projection.target, { kind: 'character', id: '角色甲.png', chatId: '会话甲' });
    assert.equal(projection.total, 52);
    assert.equal(projection.rows.length, 50);
    assert.equal(projection.rows[0].index, 2);
    assert.equal(projection.rows.at(-1).index, 51);
    assert.equal(projection.rows[0].role, 'system');
    assert.equal(projection.rows[1].role, 'system');
    assert.equal(projection.rows[2].text, '显示文本');
    assert.equal(projection.rows[2].role, 'user');
    const encoded = JSON.stringify(projection);
    assert.equal(encoded.includes('hidden-reasoning'), false);
    assert.equal(encoded.includes('hidden-bias'), false);
    assert.deepEqual(Object.keys(projection.rows[0]), ['index', 'author', 'text', 'role', 'rich']);
});

test('empty chat publishes an empty row list', async () => {
    const { calls, reader } = harness(characterState([]));
    assert.equal(await reader, true);
    await until(() => projections(calls).length === 1);
    assert.deepEqual(projections(calls)[0], {
        target: { kind: 'character', id: '角色甲.png', chatId: '会话甲' },
        total: 0,
        rows: [],
    });
});

test('group target wins and stringifies chat id', async () => {
    const { calls, reader } = harness({
        selectedGroup: '群组甲',
        groups: [{ id: '群组甲', chat_id: 7 }],
        thisChid: 0,
        characters: [{ avatar: '角色甲.png', chat: '会话甲' }],
        chat: [message({ name: '丙', mes: '一句', is_system: true })],
    });
    assert.equal(await reader, true);
    await until(() => projections(calls).length === 1);
    const projection = projections(calls)[0];
    assert.deepEqual(projection.target, { kind: 'group', id: '群组甲', chatId: '7' });
    assert.equal(projection.rows[0].role, 'system');
});

test('target switch publishes the new window without a null between', async () => {
    const { calls, eventSource, reader, setState } = harness(characterState([
        message({ mes: '甲句' }),
    ]));
    assert.equal(await reader, true);
    await until(() => projections(calls).length === 1);
    setState(characterState([message({ name: '乙', mes: '乙句' })], '角色乙.png', '会话乙'));
    eventSource.emit(event_types.CHAT_CHANGED);
    await until(() => projections(calls).length === 2);
    assert.equal(projections(calls)[1].target.id, '角色乙.png');
    assert.equal(projections(calls).some(item => item === null), false);
});

test('leaving the session publishes null and a path id is not a target', async () => {
    const { calls, eventSource, reader, setState } = harness(characterState([
        message({ mes: '一句' }),
    ]));
    assert.equal(await reader, true);
    await until(() => projections(calls).length === 1);
    setState(characterState([message({ mes: '一句' })], 'dir/角色.png', '会话甲'));
    eventSource.emit(event_types.CHAT_CHANGED);
    await until(() => projections(calls).length === 2);
    assert.equal(projections(calls)[1], null);

    const fresh = harness(characterState([message({ mes: '一句' })], '../角色.png', '会话甲'));
    assert.equal(await fresh.reader, true);
    await Promise.resolve();
    await Promise.resolve();
    assert.equal(projections(fresh.calls).length, 0);
});

test('unconfirmed rows publish a placeholder and no private markers', async () => {
    const placeholder = '交互内容留在 TT';
    const markers = [
        'synthetic-script',
        'synthetic-frame',
        'synthetic-slash-script',
        'synthetic-slash-iframe',
        'synthetic-slash-object',
        'synthetic-embed',
        'synthetic-onevent',
        'synthetic-slash-attr',
        'synthetic-broken',
        'synthetic-comment',
        'synthetic-hidden-mes',
        'synthetic-display-embed',
    ];
    const unsafe = [
        '前<script>synthetic-script</script>中<iframe src="synthetic-frame">内</iframe>后',
        '<script/>synthetic-slash-script',
        '<script />synthetic-slash-script-space',
        '<script/ >synthetic-slash-script-gap',
        '<iframe/>synthetic-slash-iframe后文',
        '<object/>synthetic-slash-object后文',
        '<embed src="synthetic-embed">后文',
        '<img OnError="synthetic-onevent">',
        '<img/onerror=synthetic-slash-attr>',
        '<div/oNclick=synthetic-slash-attr-mixed>',
        '<script synthetic-broken',
        '<!-- synthetic-comment -->可见',
    ];
    const { calls, reader } = harness(characterState([
        message({ mes: '普通中文 **markdown** 1 < 2' }),
        message({ mes: '价格<10 且 a<=b' }),
        message({
            mes: 'synthetic-hidden-mes<script>synthetic-script</script>',
            extra: { display_text: '已有显示文本' },
        }),
        message({
            mes: 'synthetic-hidden-mes',
            extra: { display_text: '<embed>synthetic-display-embed' },
        }),
        ...unsafe.map(mes => message({ mes })),
    ]));
    assert.equal(await reader, true);
    await until(() => projections(calls).length === 1);
    const projection = projections(calls)[0];
    const rows = projection.rows;
    assert.equal(rows[0].text, '普通中文 **markdown** 1 < 2');
    assert.equal(rows[0].rich, false);
    assert.equal(rows[1].text, '价格<10 且 a<=b');
    assert.equal(rows[1].rich, false);
    assert.equal(rows[2].text, '已有显示文本');
    assert.equal(rows[2].rich, false);
    for (const row of rows.slice(3)) {
        assert.equal(row.text, placeholder);
        assert.equal(row.rich, true);
    }
    const encoded = JSON.stringify(projection);
    for (const marker of markers) {
        assert.equal(encoded.includes(marker), false, marker);
    }
});

test('swipe and loaded history publish through the same command', async () => {
    const { calls, eventSource, reader, setState } = harness(characterState([
        message({ mes: '第一候选' }),
    ]));
    assert.equal(await reader, true);
    await until(() => projections(calls).length === 1);
    setState(characterState([message({ mes: '第二候选' })]));
    eventSource.emit(event_types.MESSAGE_SWIPED);
    await until(() => projections(calls).length === 2);
    assert.equal(projections(calls)[1].rows[0].text, '第二候选');
    const older = [message({ mes: '更早' }), message({ mes: '第二候选' })];
    setState(characterState(older));
    eventSource.emit(event_types.MORE_MESSAGES_LOADED);
    await until(() => projections(calls).length === 3);
    assert.equal(projections(calls)[2].total, 2);
    assert.deepEqual(projections(calls)[2].rows.map(row => row.index), [0, 1]);
});

test('in-flight publishes collapse to the latest projection', async () => {
    let release;
    const gate = new Promise(resolve => {
        release = resolve;
    });
    let held = true;
    const { calls, eventSource, reader, setState } = harness(characterState([
        message({ mes: '一' }),
    ]), {
        publish: async () => {
            if (held) {
                held = false;
                await gate;
            }
            return true;
        },
    });
    const started = reader;
    await until(() => calls.some(call => call.command === 'yy_publish_projection'));
    setState(characterState([message({ mes: '二' })]));
    eventSource.emit(event_types.MESSAGE_EDITED);
    setState(characterState([message({ mes: '三' })]));
    eventSource.emit(event_types.MESSAGE_UPDATED);
    for (let step = 0; step < 10; step++) {
        await Promise.resolve();
    }
    release();
    assert.equal(await started, true);
    await until(() => projections(calls).length === 2);
    assert.deepEqual(projections(calls).map(item => item.rows[0].text), ['一', '三']);
});

test('a stale async read is dropped', async () => {
    let releaseFirst;
    let reads = 0;
    const first = characterState([message({ mes: '旧' })]);
    const second = characterState([message({ mes: '新' })], '角色乙.png', '会话乙');
    const eventSource = new EventEmitter();
    const calls = [];
    let current = null;
    const reader = startYyNativeReader({
        platform: 'macos',
        eventSource,
        invoke: async (command, args) => {
            calls.push({ command, projection: args?.projection });
            return true;
        },
        readSession: () => {
            reads += 1;
            if (reads === 1) {
                return null;
            }
            if (reads === 2) {
                return new Promise(resolve => {
                    releaseFirst = () => resolve(first);
                });
            }
            return second;
        },
    });
    assert.equal(await reader, true);
    eventSource.emit(event_types.CHAT_CHANGED);
    await Promise.resolve();
    current = second;
    eventSource.emit(event_types.CHAT_CHANGED);
    await until(() => projections(calls).length === 1);
    releaseFirst();
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
    assert.equal(projections(calls).length, 1);
    assert.equal(projections(calls)[0].rows[0].text, '新');
    assert.equal(current, second);
});

test('a failed publish stops later snapshots', async () => {
    let allow = true;
    const { calls, eventSource, reader, setState } = harness(characterState([
        message({ mes: '一句' }),
    ]), {
        publish: async () => allow,
    });
    assert.equal(await reader, true);
    await until(() => projections(calls).length === 1);
    allow = false;
    setState(characterState([message({ mes: '二句' })]));
    eventSource.emit(event_types.MESSAGE_EDITED);
    await until(() => projections(calls).length === 2);
    for (let step = 0; step < 10; step++) {
        await Promise.resolve();
    }
    const afterStop = projections(calls).length;
    setState(characterState([message({ mes: '三句' })]));
    eventSource.emit(event_types.MESSAGE_UPDATED);
    for (let step = 0; step < 10; step++) {
        await Promise.resolve();
    }
    assert.equal(projections(calls).length, afterStop);
});
