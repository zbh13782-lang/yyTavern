import assert from 'node:assert/strict';
import test from 'node:test';
import { createYyV2ActionRunner } from '../src/tauri/main/services/yy-live/actions.js';
import { startYyNativeReader } from '../src/tauri/main/services/yy-live/native-reader.js';
import {
    ChatChangedBeforeSendError,
    advanceGenerationEpoch,
    createProvidedNormalSend,
    noteProvidedSendAccepted,
    readNormalSendInput,
    recordProvidedGenerationEpoch,
} from '../src/scripts/tauri/generation/normal-send-input.js';

function characterState(avatar = '角色甲.png', chat = '会话甲', thisChid = 0) {
    return {
        selectedGroup: null,
        groups: [],
        thisChid,
        characters: [{ avatar, chat }],
        chat: [],
    };
}

function groupState() {
    return {
        selectedGroup: '群甲',
        groups: [{ id: '群甲', chat_id: '群会话' }],
        thisChid: 0,
        characters: [{ avatar: '角色甲.png', chat: '会话甲' }],
        chat: [],
    };
}

const characterTarget = { kind: 'character', id: '角色甲.png', chatId: '会话甲' };
const groupTarget = { kind: 'group', id: '群甲', chatId: '群会话' };

function sendAction(actionId, text, target = characterTarget) {
    return { actionId, action: 'send', target, text };
}

function stopAction(actionId, generation, target = characterTarget) {
    return { actionId, action: 'stop', target, generation };
}

function acceptSend(type, options) {
    const provided = readNormalSendInput(options);
    const epoch = advanceGenerationEpoch();
    recordProvidedGenerationEpoch(provided, epoch);
    noteProvidedSendAccepted(provided, { mes: provided.text });
    return { type, provided };
}

function runnerFor(readSession, generate, extras = {}) {
    return createYyV2ActionRunner({
        readSession,
        generate,
        present: async () => {},
        stopGeneration() {},
        ...extras,
    });
}

test('v1 reader does not bind v2 actions', async () => {
    const commands = [];
    const eventSource = { on() {}, removeListener() {} };
    const disabled = await startYyNativeReader({
        platform: 'macos',
        invoke: async (command) => {
            commands.push(command);
            return false;
        },
        eventSource,
        readSession: async () => characterState(),
    });
    const started = await startYyNativeReader({
        platform: 'macos',
        invoke: async (command) => {
            commands.push(command);
            if (command === 'yy_native_reader_enabled') return true;
            if (command === 'yy_publish_projection') return true;
            return false;
        },
        eventSource,
        readSession: async () => characterState(),
    });
    const otherPlatform = await startYyNativeReader({
        platform: 'linux',
        invoke: async (command) => {
            commands.push(command);
            return true;
        },
        eventSource,
    });
    assert.equal(disabled, false);
    assert.equal(started, true);
    assert.equal(otherPlatform, false);
    assert.deepEqual(commands, [
        'yy_native_reader_enabled',
        'yy_native_reader_enabled',
        'yy_publish_projection',
    ]);
});

test('send uses thisChid and accepts only its own provided send', async () => {
    const calls = [];
    let release;
    let started;
    const startedPromise = new Promise((resolve) => {
        started = resolve;
    });
    const runner = runnerFor(async () => characterState(), (type, options) => {
        calls.push(readNormalSendInput(options));
        started();
        return new Promise((resolve) => {
            release = () => {
                acceptSend(type, options);
                resolve();
            };
        });
    });
    const pending = runner.run(sendAction('s1', '合成一句甲'));
    await startedPromise;
    const other = createProvidedNormalSend({
        text: '另一句',
        identity: { characterId: 0, chatId: '会话甲' },
    });
    noteProvidedSendAccepted(other, { mes: '另一句' });
    let settled = false;
    pending.then(() => {
        settled = true;
    });
    await Promise.resolve();
    assert.equal(settled, false);
    assert.equal(calls.length, 1);
    assert.equal(calls[0].identity.characterId, '0');
    assert.equal(calls[0].identity.groupId, null);
    assert.equal(calls[0].identity.chatId, '会话甲');
    assert.equal(calls[0].text, '合成一句甲');
    release();
    const receipt = await pending;
    assert.deepEqual(receipt, { actionId: 's1', status: 'accepted', generation: 1 });
    assert.equal(JSON.stringify(receipt).includes('合成一句甲'), false);
});

test('a different provided send ending the call is unavailable', async () => {
    const other = createProvidedNormalSend({
        text: '另一句',
        identity: { characterId: 0, chatId: '会话甲' },
    });
    const runner = runnerFor(async () => characterState(), () => {
        noteProvidedSendAccepted(other, { mes: '另一句' });
    });
    const receipt = await runner.run(sendAction('s-other', '合成一句乙'));
    assert.deepEqual(receipt, { actionId: 's-other', status: 'rejected', reason: 'unavailable' });
    assert.equal(JSON.stringify(receipt).includes('合成一句乙'), false);
});

test('send rejects commands, empty text, stale targets, and unknown fields', async () => {
    let reads = 0;
    let generates = 0;
    const runner = runnerFor(async () => {
        reads += 1;
        return characterState('角色乙.png', '会话乙');
    }, () => {
        generates += 1;
    });
    const command = await runner.run(sendAction('cmd', '  /send'));
    const empty = await runner.run(sendAction('empty', ''));
    const stale = await runner.run(sendAction('stale', '你好'));
    const extra = await runner.run({ ...sendAction('file', '你好'), file: 'a.png' });
    const group = await runner.run(sendAction('group', '你好', groupTarget));
    assert.deepEqual(command, { actionId: 'cmd', status: 'rejected', reason: 'command' });
    assert.deepEqual(empty, { actionId: 'empty', status: 'rejected', reason: 'unavailable' });
    assert.deepEqual(stale, { actionId: 'stale', status: 'rejected', reason: 'identity' });
    assert.deepEqual(extra, { actionId: 'file', discarded: true });
    assert.equal(extra.status, undefined);
    assert.deepEqual(group, { actionId: 'group', status: 'rejected', reason: 'identity' });
    assert.equal(generates, 0);
    assert.equal(reads, 2);
});

test('whitespace is sent and a failed send consumes its generation', async () => {
    let attempt = 0;
    const runner = runnerFor(async () => characterState(), (type, options) => {
        attempt += 1;
        const provided = readNormalSendInput(options);
        if (attempt === 2) {
            throw new ChatChangedBeforeSendError(provided.identity, {
                groupId: null,
                characterId: '0',
                chatId: '其他',
            });
        }
        acceptSend(type, options);
    });
    const blank = await runner.run(sendAction('blank', '   '));
    const failed = await runner.run(sendAction('fail', '第二句'));
    const accepted = await runner.run(sendAction('ok', '第三句'));
    assert.equal(blank.status, 'accepted');
    assert.equal(blank.generation, 1);
    assert.deepEqual(failed, { actionId: 'fail', status: 'rejected', reason: 'identity' });
    assert.equal(failed.generation, undefined);
    assert.equal(accepted.generation, 3);
});

test('a repeated actionId does not call Generate again', async () => {
    let calls = 0;
    let release;
    let started;
    const startedPromise = new Promise((resolve) => {
        started = resolve;
    });
    const runner = runnerFor(async () => characterState(), (type, options) => {
        calls += 1;
        started();
        return new Promise((resolve) => {
            release = () => {
                acceptSend(type, options);
                resolve();
            };
        });
    });
    const action = sendAction('same', '只一次');
    const first = runner.run(action);
    const second = await runner.run(action);
    await startedPromise;
    assert.deepEqual(second, { actionId: 'same', suppressed: true });
    assert.equal(second.status, undefined);
    assert.equal(calls, 1);
    release();
    const receipt = await first;
    const third = await runner.run(action);
    assert.deepEqual(third, receipt);
    assert.equal(calls, 1);
});

test('stop calls stopGeneration once for the current epoch only', async () => {
    const stops = [];
    const runner = runnerFor(async () => characterState(), acceptSend, {
        stopGeneration() {
            stops.push('stop');
        },
    });
    const sent = await runner.run(sendAction('s', '要停的一句'));
    const unknown = await runner.run(stopAction('missing', 9));
    const first = await runner.run(stopAction('t1', sent.generation));
    const again = await runner.run(stopAction('t2', sent.generation));
    const replay = await runner.run(stopAction('t1', sent.generation));
    advanceGenerationEpoch();
    const replaced = await runner.run(stopAction('t3', sent.generation));
    assert.deepEqual(unknown, { actionId: 'missing', status: 'rejected', reason: 'unavailable', generation: 9 });
    assert.deepEqual(first, { actionId: 't1', status: 'accepted', generation: sent.generation });
    assert.deepEqual(again, { actionId: 't2', status: 'accepted', generation: sent.generation });
    assert.deepEqual(replay, first);
    assert.deepEqual(replaced, { actionId: 't3', status: 'rejected', reason: 'generation', generation: sent.generation });
    assert.deepEqual(stops, ['stop']);
});

test('group send and stop are unavailable after the target matches', async () => {
    let generates = 0;
    let stops = 0;
    const clicks = [];
    const runner = runnerFor(async () => groupState(), () => {
        generates += 1;
    }, {
        stopGeneration() {
            stops += 1;
        },
        document: {
            querySelector() {
                return { click() { clicks.push('click'); } };
            },
        },
    });
    const opened = await runner.run({ actionId: 'open', action: 'openExtensions', target: groupTarget });
    const sent = await runner.run(sendAction('send', '群消息', groupTarget));
    const stopped = await runner.run(stopAction('stop', 1, groupTarget));
    const staleStop = await runner.run(stopAction('stale-stop', 1, characterTarget));
    assert.deepEqual(opened, { actionId: 'open', status: 'accepted' });
    assert.deepEqual(clicks, ['click']);
    assert.deepEqual(sent, { actionId: 'send', status: 'rejected', reason: 'unavailable' });
    assert.deepEqual(stopped, { actionId: 'stop', status: 'rejected', reason: 'unavailable', generation: 1 });
    assert.deepEqual(staleStop, { actionId: 'stale-stop', status: 'rejected', reason: 'identity', generation: 1 });
    assert.equal(generates, 0);
    assert.equal(stops, 0);
});

test('openExtensions clicks only after present, and a changed session stays closed', async () => {
    let state = characterState();
    const clicks = [];
    let presents = 0;
    const runner = createYyV2ActionRunner({
        readSession: async () => state,
        present: async () => {
            presents += 1;
            if (presents === 2) {
                state = characterState('角色乙.png', '会话乙');
            }
        },
        generate() {},
        stopGeneration() {},
        document: {
            querySelector() {
                return { click() { clicks.push(presents); } };
            },
        },
    });
    const opened = await runner.run({ actionId: 'open-1', action: 'openExtensions', target: characterTarget });
    const moved = await runner.run({ actionId: 'open-2', action: 'openExtensions', target: characterTarget });
    const broken = createYyV2ActionRunner({
        readSession: async () => characterState(),
        present: async () => {
            throw new Error('present failed');
        },
        document: {
            querySelector() {
                throw new Error('clicked');
            },
        },
    });
    const hidden = await broken.run({ actionId: 'open-3', action: 'openExtensions', target: characterTarget });
    const missing = createYyV2ActionRunner({
        readSession: async () => characterState(),
        present: async () => {},
        document: { querySelector() { return null; } },
    });
    const absent = await missing.run({ actionId: 'open-4', action: 'openExtensions', target: characterTarget });
    assert.deepEqual(opened, { actionId: 'open-1', status: 'accepted' });
    assert.deepEqual(clicks, [1]);
    assert.deepEqual(moved, { actionId: 'open-2', status: 'rejected', reason: 'identity' });
    assert.deepEqual(hidden, { actionId: 'open-3', status: 'rejected', reason: 'unavailable' });
    assert.deepEqual(absent, { actionId: 'open-4', status: 'rejected', reason: 'unavailable' });
});
