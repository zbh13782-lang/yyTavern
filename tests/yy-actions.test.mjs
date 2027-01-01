import assert from 'node:assert/strict';
import test from 'node:test';
import { createYyV2ActionRunner } from '../src/tauri/main/services/yy-live/actions.js';
import { startYyNativeReader } from '../src/tauri/main/services/yy-live/native-reader.js';
import {
    ChatChangedBeforeSendError,
    createProvidedNormalSend,
    generationBusy,
    noteProvidedSendAccepted,
    readNormalSendInput,
    withGeneration,
} from '../src/scripts/tauri/generation/normal-send-input.js';

function characterState(avatar = '角色甲.png', chat = '会话甲', thisChid = 0) {
    const characters = Array.from({ length: thisChid + 1 }, (_, index) => (
        index === thisChid ? { avatar, chat } : { avatar: `占位${index}.png`, chat: `占位${index}` }
    ));
    return {
        selectedGroup: null,
        groups: [],
        thisChid,
        characters,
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
    noteProvidedSendAccepted(provided, { mes: provided.text });
    return { type, provided };
}

function flushGeneration() {
    return new Promise(resolve => setImmediate(resolve));
}

function deferred() {
    let resolve;
    const promise = new Promise((done) => {
        resolve = done;
    });
    return { promise, resolve };
}

function runnerFor(readSession, generate, extras = {}) {
    return createYyV2ActionRunner({
        readSession,
        generate,
        present: async () => {},
        stopGeneration: owner => owner.stop(),
        ...extras,
    });
}

function trackedGenerate(run) {
    return (type, options) => withGeneration(type, options, false, async (owner) => {
        const controller = new AbortController();
        owner?.attachController(controller);
        return await run({ type, options, owner, controller });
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
    const release = deferred();
    const started = deferred();
    const runner = runnerFor(async () => characterState('角色甲.png', '会话甲', 7), trackedGenerate(async ({ type, options }) => {
        calls.push(readNormalSendInput(options));
        started.resolve();
        return await new Promise((done) => {
            release.promise.then(() => {
                acceptSend(type, options);
                done();
            });
        });
    }));
    const pending = runner.run(sendAction('s1', '合成一句甲'));
    await started.promise;
    const other = createProvidedNormalSend({
        text: '另一句',
        identity: { characterId: 7, chatId: '会话甲' },
    });
    noteProvidedSendAccepted(other, { mes: '另一句' });
    let settled = false;
    pending.then(() => {
        settled = true;
    });
    await Promise.resolve();
    assert.equal(settled, false);
    assert.equal(calls.length, 1);
    assert.equal(calls[0].identity.characterId, '7');
    assert.equal(calls[0].identity.groupId, null);
    assert.equal(calls[0].identity.chatId, '会话甲');
    assert.equal(calls[0].text, '合成一句甲');
    release.resolve();
    const receipt = await pending;
    assert.deepEqual(receipt, { actionId: 's1', status: 'accepted', generation: 1 });
    assert.equal(JSON.stringify(receipt).includes('合成一句甲'), false);
});

test('a different provided send ending the call is unavailable', async () => {
    const other = createProvidedNormalSend({
        text: '另一句',
        identity: { characterId: 0, chatId: '会话甲' },
    });
    const runner = runnerFor(async () => characterState(), trackedGenerate(() => {
        noteProvidedSendAccepted(other, { mes: '另一句' });
    }));
    const receipt = await runner.run(sendAction('s-other', '合成一句乙'));
    assert.deepEqual(receipt, { actionId: 's-other', status: 'rejected', reason: 'unavailable' });
    assert.equal(JSON.stringify(receipt).includes('合成一句乙'), false);
});

test('send rejects commands, empty text, and unknown fields after identity', async () => {
    let reads = 0;
    let generates = 0;
    const runner = runnerFor(async () => {
        reads += 1;
        return characterState();
    }, () => {
        generates += 1;
    });
    const command = await runner.run(sendAction('cmd', '  /send'));
    const empty = await runner.run(sendAction('empty', ''));
    const extra = await runner.run({ ...sendAction('file', '你好'), file: 'a.png' });
    assert.deepEqual(command, { actionId: 'cmd', status: 'rejected', reason: 'command' });
    assert.deepEqual(empty, { actionId: 'empty', status: 'rejected', reason: 'unavailable' });
    assert.deepEqual(extra, { actionId: 'file', discarded: true });
    assert.equal(extra.status, undefined);
    assert.equal(generates, 0);
    assert.equal(reads, 2);
});

test('stale identity is rejected before empty and slash checks', async () => {
    let reads = 0;
    let generates = 0;
    const runner = runnerFor(async () => {
        reads += 1;
        return characterState('角色乙.png', '会话乙');
    }, () => {
        generates += 1;
    });
    const stale = await runner.run(sendAction('stale', '你好'));
    const staleEmpty = await runner.run(sendAction('stale-empty', ''));
    const staleCommand = await runner.run(sendAction('stale-command', '/send'));
    const group = await runner.run(sendAction('group', '你好', groupTarget));
    assert.deepEqual(stale, { actionId: 'stale', status: 'rejected', reason: 'identity' });
    assert.deepEqual(staleEmpty, { actionId: 'stale-empty', status: 'rejected', reason: 'identity' });
    assert.deepEqual(staleCommand, { actionId: 'stale-command', status: 'rejected', reason: 'identity' });
    assert.deepEqual(group, { actionId: 'group', status: 'rejected', reason: 'identity' });
    assert.equal(generates, 0);
    assert.equal(reads, 4);
});

test('whitespace is sent and a failed send consumes its generation', async () => {
    let attempt = 0;
    const runner = runnerFor(async () => characterState(), trackedGenerate(({ type, options }) => {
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
    }));
    const blank = await runner.run(sendAction('blank', '   '));
    await flushGeneration();
    const failed = await runner.run(sendAction('fail', '第二句'));
    await flushGeneration();
    const accepted = await runner.run(sendAction('ok', '第三句'));
    assert.equal(blank.status, 'accepted');
    assert.equal(blank.generation, 1);
    assert.deepEqual(failed, { actionId: 'fail', status: 'rejected', reason: 'identity' });
    assert.equal(failed.generation, undefined);
    assert.equal(accepted.generation, 3);
});

test('a repeated actionId does not call Generate again', async () => {
    let calls = 0;
    const release = deferred();
    const started = deferred();
    const runner = runnerFor(async () => characterState(), trackedGenerate(({ type, options }) => {
        calls += 1;
        started.resolve();
        return new Promise((done) => {
            release.promise.then(() => {
                acceptSend(type, options);
                done();
            });
        });
    }));
    const action = sendAction('same', '只一次');
    const first = runner.run(action);
    const second = await runner.run(action);
    await started.promise;
    assert.deepEqual(second, { actionId: 'same', suppressed: true });
    assert.equal(second.status, undefined);
    assert.equal(calls, 1);
    release.resolve();
    const receipt = await first;
    const third = await runner.run(action);
    assert.deepEqual(third, receipt);
    assert.equal(calls, 1);
});

test('parallel send rejects another actionId and keeps a repeated actionId from resending', async () => {
    let calls = 0;
    const release = deferred();
    const started = deferred();
    const finished = deferred();
    const runner = runnerFor(async () => characterState(), trackedGenerate(async ({ type, options }) => {
        calls += 1;
        started.resolve();
        acceptSend(type, options);
        await release.promise;
        await withGeneration('quiet', {}, false, async () => {});
        finished.resolve();
    }));
    const first = runner.run(sendAction('s1', '只送一句'));
    await started.promise;
    const accepted = await first;
    assert.deepEqual(accepted, { actionId: 's1', status: 'accepted', generation: 1 });
    assert.equal(generationBusy(), true);
    const parallel = await runner.run(sendAction('s2', '并行一句'));
    const replay = await runner.run(sendAction('s1', '只送一句'));
    assert.deepEqual(parallel, { actionId: 's2', status: 'rejected', reason: 'unavailable' });
    assert.deepEqual(replay, accepted);
    assert.equal(calls, 1);
    release.resolve();
    await finished.promise;
    await flushGeneration();
    assert.equal(generationBusy(), false);
    const after = runner.run(sendAction('s3', '下一句'));
    const receipt = await after;
    assert.equal(receipt.status, 'accepted');
    assert.equal(receipt.generation, 2);
});

test('stop stops the current generation once', async () => {
    const stops = [];
    const release = deferred();
    const oldStream = { stopped: 0, onStopStreaming() { this.stopped += 1; } };
    const runner = runnerFor(async () => characterState(), trackedGenerate(async ({ type, options, owner, controller }) => {
        owner.attachStream(oldStream);
        acceptSend(type, options);
        await release.promise;
        assert.equal(controller.signal.aborted, true);
    }), {
        stopGeneration(owner) {
            stops.push(owner);
            return owner.stop();
        },
    });
    const pending = runner.run(sendAction('s', '要停的一句'));
    const sent = await pending;
    const unknown = await runner.run(stopAction('missing', 9));
    const first = await runner.run(stopAction('t1', sent.generation));
    const again = await runner.run(stopAction('t2', sent.generation));
    const replay = await runner.run(stopAction('t1', sent.generation));
    assert.deepEqual(unknown, { actionId: 'missing', status: 'rejected', reason: 'unavailable', generation: 9 });
    assert.deepEqual(first, { actionId: 't1', status: 'accepted', generation: sent.generation });
    assert.deepEqual(again, { actionId: 't2', status: 'accepted', generation: sent.generation });
    assert.deepEqual(replay, first);
    assert.equal(stops.length, 1);
    assert.equal(oldStream.stopped, 1);
    release.resolve();
});

test('an old stop never cancels an independent request', async () => {
    const release = deferred();
    let oldController;
    const runner = runnerFor(async () => characterState(), trackedGenerate(async ({ type, options, controller }) => {
        oldController = controller;
        acceptSend(type, options);
        await release.promise;
    }));
    const sent = await runner.run(sendAction('s', '旧的一句'));
    const newController = new AbortController();
    const newRelease = deferred();
    const newGeneration = withGeneration('normal', {}, false, async () => {
        await newRelease.promise;
    });
    await Promise.resolve();
    const replaced = await runner.run(stopAction('t3', sent.generation));
    assert.deepEqual(replaced, { actionId: 't3', status: 'rejected', reason: 'generation', generation: sent.generation });
    assert.equal(newController.signal.aborted, false);
    assert.equal(oldController.signal.aborted, false);
    release.resolve();
    newRelease.resolve();
    await newGeneration;
    await flushGeneration();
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
