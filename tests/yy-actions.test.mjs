import assert from 'node:assert/strict';
import test from 'node:test';
import { createYyV2ActionRunner } from '../src/tauri/main/services/yy-live/actions.js';
import { startYyNativeReader } from '../src/tauri/main/services/yy-live/native-reader.js';
import { startYyV2Page } from '../src/tauri/main/services/yy-live/v2-page.js';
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
        present: async () => true,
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

function fakeDrawer({ open = false, resizing = false, onClick = () => {}, autoOpen = true } = {}) {
    let isOpen = open;
    const listeners = new Set();
    const panel = {
        classList: {
            contains(name) {
                if (name === 'openDrawer') return isOpen;
                if (name === 'closedDrawer') return !isOpen;
                if (name === 'resizing') return resizing;
                return false;
            },
        },
        addEventListener(type, listener) {
            if (type === 'tt-drawer-state-change') listeners.add(listener);
        },
        removeEventListener(type, listener) {
            if (type === 'tt-drawer-state-change') listeners.delete(listener);
        },
    };
    const opener = {
        click() {
            onClick();
            if (!autoOpen) {
                return;
            }
            isOpen = true;
            for (const listener of listeners) listener();
        },
    };
    const drawer = { classList: { contains: name => name === 'resizing' && resizing } };
    const document = {
        querySelector(selector) {
            return selector === '.drawer-opener[data-target="extensions-settings-button"]' ? opener : null;
        },
        getElementById(id) {
            if (id === 'rm_extensions_block') return panel;
            if (id === 'extensions-settings-button') return drawer;
            return null;
        },
    };
    return {
        document,
        setOpen(value) { isOpen = value; },
        isOpen: () => isOpen,
        notify() { for (const listener of listeners) listener(); },
    };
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
    assert.deepEqual(extra, { actionId: 'file', status: 'rejected', reason: 'unavailable' });
    assert.equal(extra.status, 'rejected');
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

test('actions with an actionId return a legal rejected receipt for invalid targets', async () => {
    let generates = 0;
    const runner = runnerFor(async () => characterState(), () => {
        generates += 1;
    });
    const invalidTarget = { kind: 'character', id: '../角色甲.png', chatId: '会话甲' };
    const opened = await runner.run({ actionId: 'bad-open', action: 'openExtensions', target: invalidTarget });
    const sent = await runner.run(sendAction('bad-send', '你好', invalidTarget));
    const stopped = await runner.run(stopAction('bad-stop', 1, invalidTarget));
    assert.deepEqual(opened, { actionId: 'bad-open', status: 'rejected', reason: 'identity' });
    assert.deepEqual(sent, { actionId: 'bad-send', status: 'rejected', reason: 'identity' });
    assert.deepEqual(stopped, { actionId: 'bad-stop', status: 'rejected', reason: 'identity', generation: 1 });
    assert.equal(generates, 0);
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
    const drawer = fakeDrawer({ onClick: () => clicks.push('click') });
    const runner = runnerFor(async () => groupState(), () => {
        generates += 1;
    }, {
        stopGeneration() {
            stops += 1;
        },
        document: drawer.document,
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
    const drawer = fakeDrawer({ onClick: () => clicks.push(presents) });
    const runner = createYyV2ActionRunner({
        readSession: async () => state,
        present: async () => {
            presents += 1;
            if (presents === 2) {
                state = characterState('角色乙.png', '会话乙');
            }
            return true;
        },
        generate() {},
        stopGeneration() {},
        document: drawer.document,
    });
    const opened = await runner.run({ actionId: 'open-1', action: 'openExtensions', target: characterTarget });
    const moved = await runner.run({ actionId: 'open-2', action: 'openExtensions', target: characterTarget });
    const broken = createYyV2ActionRunner({
        readSession: async () => characterState(),
        present: async () => {
            throw new Error('present failed');
        },
        document: fakeDrawer().document,
    });
    const hidden = await broken.run({ actionId: 'open-3', action: 'openExtensions', target: characterTarget });
    const missingDrawer = fakeDrawer();
    missingDrawer.document.querySelector = () => null;
    const missing = createYyV2ActionRunner({
        readSession: async () => characterState(),
        present: async () => true,
        document: missingDrawer.document,
    });
    const absent = await missing.run({ actionId: 'open-4', action: 'openExtensions', target: characterTarget });
    assert.deepEqual(opened, { actionId: 'open-1', status: 'accepted' });
    assert.deepEqual(clicks, [1]);
    assert.deepEqual(moved, { actionId: 'open-2', status: 'rejected', reason: 'identity' });
    assert.deepEqual(hidden, { actionId: 'open-3', status: 'rejected', reason: 'unavailable' });
    assert.deepEqual(absent, { actionId: 'open-4', status: 'rejected', reason: 'unavailable' });
});


test('openExtensions waits for the drawer terminal state and reports present failures', async () => {
    let clicks = 0;
    const alreadyOpen = fakeDrawer({ open: true, onClick: () => { clicks += 1; } });
    const runnerOpen = runnerFor(async () => characterState(), () => {}, { document: alreadyOpen.document });
    const opened = await runnerOpen.run({ actionId: 'open-open', action: 'openExtensions', target: characterTarget });
    assert.deepEqual(opened, { actionId: 'open-open', status: 'accepted' });
    assert.equal(clicks, 0);

    const noPresent = fakeDrawer({ onClick: () => { clicks += 1; } });
    const runnerNoPresent = runnerFor(async () => characterState(), () => {}, {
        present: async () => false,
        document: noPresent.document,
    });
    const rejectedPresent = await runnerNoPresent.run({ actionId: 'open-false', action: 'openExtensions', target: characterTarget });
    assert.deepEqual(rejectedPresent, { actionId: 'open-false', status: 'rejected', reason: 'unavailable' });
    assert.equal(clicks, 0);

    const resizing = fakeDrawer({ resizing: true, onClick: () => { clicks += 1; } });
    const runnerResizing = runnerFor(async () => characterState(), () => {}, { document: resizing.document });
    const rejectedResizing = await runnerResizing.run({ actionId: 'open-resizing', action: 'openExtensions', target: characterTarget });
    assert.deepEqual(rejectedResizing, { actionId: 'open-resizing', status: 'rejected', reason: 'unavailable' });
    assert.equal(clicks, 0);

    const delayed = fakeDrawer({ autoOpen: false });
    const runnerDelayed = runnerFor(async () => characterState(), () => {}, {
        document: delayed.document,
        openTimeoutMs: 1000,
    });
    const pending = runnerDelayed.run({ actionId: 'open-delayed', action: 'openExtensions', target: characterTarget });
    await flushGeneration();
    delayed.setOpen(true);
    delayed.notify();
    assert.deepEqual(await pending, { actionId: 'open-delayed', status: 'accepted' });

    const stuck = fakeDrawer({ autoOpen: false });
    const runnerStuck = runnerFor(async () => characterState(), () => {}, {
        document: stuck.document,
        openTimeoutMs: 5,
    });
    const timedOut = await runnerStuck.run({ actionId: 'open-timeout', action: 'openExtensions', target: characterTarget });
    assert.deepEqual(timedOut, { actionId: 'open-timeout', status: 'rejected', reason: 'unavailable' });

    let state = characterState();
    const movedDrawer = fakeDrawer({ onClick: () => { state = characterState('角色乙.png', '会话乙'); } });
    const runnerMoved = runnerFor(async () => state, () => {}, { document: movedDrawer.document });
    const moved = await runnerMoved.run({ actionId: 'open-moved', action: 'openExtensions', target: characterTarget });
    assert.deepEqual(moved, { actionId: 'open-moved', status: 'rejected', reason: 'identity' });
});

test('stop priority rejects an old generation after a newer acceptance and skips ended owners', async () => {
    let attempt = 0;
    const releaseFirst = deferred();
    const releaseSecond = deferred();
    const stops = [];
    const runner = runnerFor(async () => characterState(), trackedGenerate(async ({ type, options }) => {
        attempt += 1;
        acceptSend(type, options);
        if (attempt === 1) {
            await releaseFirst.promise;
        } else if (attempt === 2) {
            await releaseSecond.promise;
        }
    }), {
        stopGeneration(owner) {
            stops.push(owner);
            return owner.stop();
        },
    });
    const first = await runner.run(sendAction('s1', '第一句'));
    const stoppedFirst = await runner.run(stopAction('t1', first.generation));
    assert.deepEqual(stoppedFirst, { actionId: 't1', status: 'accepted', generation: 1 });
    assert.equal(stops.length, 1);
    releaseFirst.resolve();
    await flushGeneration();

    const second = await runner.run(sendAction('s2', '第二句'));
    const oldStopped = await runner.run(stopAction('t2', first.generation));
    assert.deepEqual(oldStopped, { actionId: 't2', status: 'rejected', reason: 'generation', generation: 1 });
    assert.equal(stops.length, 1);
    const stoppedSecond = await runner.run(stopAction('t3', second.generation));
    assert.deepEqual(stoppedSecond, { actionId: 't3', status: 'accepted', generation: 2 });
    assert.equal(stops.length, 2);
    releaseSecond.resolve();
    await flushGeneration();

    let endedStopCalls = 0;
    const endedRunner = runnerFor(async () => characterState(), trackedGenerate(async ({ type, options }) => {
        acceptSend(type, options);
    }), {
        stopGeneration() {
            endedStopCalls += 1;
            return 'accepted';
        },
    });
    const ended = await endedRunner.run(sendAction('ended', '已经结束'));
    await flushGeneration();
    const endedStop = await endedRunner.run(stopAction('t-ended', ended.generation));
    assert.deepEqual(endedStop, { actionId: 't-ended', status: 'rejected', reason: 'unavailable', generation: ended.generation });
    assert.equal(endedStopCalls, 0);
});

test('v2 page binds once and reports results only after a successful bind', async () => {
    const calls = [];
    const errors = [];
    const previousError = console.error;
    console.error = (...args) => errors.push(args);
    const eventSource = { on() {}, removeListener() {} };
    try {
        let deliver = null;
        const disabled = await startYyV2Page({
            platform: 'macos',
            eventSource,
            invoke: async (command, args) => {
                calls.push({ command, args });
                return false;
            },
            channelFactory: (onmessage) => {
                deliver = onmessage;
                return { channel: 'disabled' };
            },
            loadScript: async () => {
                throw new Error('must not load script before a successful bind');
            },
            readSession: async () => characterState(),
        });
        assert.equal(disabled, false);
        assert.deepEqual(calls.map(call => call.command), ['yy_v2_bind']);
        assert.deepEqual(calls[0].args, { toPage: { channel: 'disabled' } });
        assert.equal(errors.length, 0);
        assert.equal(typeof deliver, 'function');

        calls.length = 0;
        let loaded = 0;
        const drawer = fakeDrawer();
        const bound = await startYyV2Page({
            platform: 'macos',
            eventSource,
            invoke: async (command, args) => {
                calls.push({ command, args });
                if (command === 'yy_v2_bind' || command === 'yy_v2_present' || command === 'yy_publish_projection') {
                    return true;
                }
                return undefined;
            },
            channelFactory: (onmessage) => {
                deliver = onmessage;
                return { channel: 'bound' };
            },
            loadScript: async () => {
                loaded += 1;
                return { Generate: async () => {}, stopGeneration: () => false };
            },
            readSession: async () => characterState(),
            document: drawer.document,
        });
        assert.equal(bound, true);
        assert.equal(loaded, 1);
        assert.equal(calls[0].command, 'yy_v2_bind');
        assert.deepEqual(calls[0].args, { toPage: { channel: 'bound' } });
        assert.equal(calls[1].command, 'yy_publish_projection');
        assert.deepEqual(calls[1].args.projection.target, characterTarget);

        deliver({ actionId: 'a-1', action: 'openExtensions', target: characterTarget });
        await flushGeneration();
        const present = calls.find(call => call.command === 'yy_v2_present');
        assert.deepEqual(present.args, { actionId: 'a-1' });
        const result = calls.find(call => call.command === 'yy_v2_result');
        assert.deepEqual(result.args, { result: { actionId: 'a-1', status: 'accepted' } });
        assert.equal(errors.length, 0);

        const linux = await startYyV2Page({ platform: 'linux', invoke: async () => true, eventSource });
        assert.equal(linux, false);
    } finally {
        console.error = previousError;
    }
});


test('v2 page dispatches queued and new actions in FIFO order and keeps stop available after send acceptance', async () => {
    const calls = [];
    const eventSource = { on() {}, removeListener() {} };
    let deliver = null;
    let releaseLoad;
    const loadGate = new Promise((resolve) => {
        releaseLoad = resolve;
    });
    const releaseGeneration = deferred();
    const drawer = fakeDrawer();
    const starting = startYyV2Page({
        platform: 'macos',
        eventSource,
        invoke: async (command, args) => {
            calls.push({ command, args });
            if (command === 'yy_v2_bind' || command === 'yy_v2_present' || command === 'yy_publish_projection') {
                return true;
            }
            if (command === 'yy_v2_result') {
                return undefined;
            }
            return false;
        },
        channelFactory: (onmessage) => {
            deliver = onmessage;
            return { channel: 'queue-test' };
        },
        loadScript: async () => {
            await loadGate;
            return {
                Generate: (type, options) => withGeneration(type, options, false, async (owner) => {
                    const controller = new AbortController();
                    owner?.attachController(controller);
                    const provided = readNormalSendInput(options);
                    noteProvidedSendAccepted(provided, { mes: provided.text });
                    await releaseGeneration.promise;
                }),
                stopGeneration: owner => owner.stop(),
            };
        },
        readSession: async () => characterState(),
        document: drawer.document,
    });
    await flushGeneration();
    assert.equal(calls[0].command, 'yy_v2_bind');
    deliver({ actionId: 'q-1', action: 'openExtensions', target: characterTarget });
    deliver({ actionId: 'q-2', action: 'openExtensions', target: characterTarget });
    releaseLoad();
    assert.equal(await starting, true);
    await flushGeneration();
    const firstResults = calls.filter(call => call.command === 'yy_v2_result').map(call => call.args.result);
    assert.deepEqual(firstResults, [
        { actionId: 'q-1', status: 'accepted' },
        { actionId: 'q-2', status: 'accepted' },
    ]);
    assert.deepEqual(calls.filter(call => call.command === 'yy_v2_present').map(call => call.args.actionId), ['q-1', 'q-2']);

    deliver(sendAction('send-1', '合成一句'));
    await flushGeneration();
    const sendResults = calls.filter(call => call.command === 'yy_v2_result').map(call => call.args.result);
    assert.deepEqual(sendResults.at(-1), { actionId: 'send-1', status: 'accepted', generation: 1 });
    deliver(stopAction('stop-1', 1));
    await flushGeneration();
    const stopResults = calls.filter(call => call.command === 'yy_v2_result').map(call => call.args.result);
    assert.deepEqual(stopResults.at(-1), { actionId: 'stop-1', status: 'accepted', generation: 1 });
    releaseGeneration.resolve();
    await flushGeneration();
});
