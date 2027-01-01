import { expect, onTestFinished, test } from '@rstest/core';
import { captureBrowserErrors, createFrontend } from '../helpers/frontend.mjs';

test('a captured normal send with a stale identity is rejected before any provider request', async () => {
    const { window, fixture, load, startHost, close } = await createFrontend();
    onTestFinished(close);
    const requests = [];
    const handle = fixture.backend.handle.bind(fixture.backend);
    fixture.backend.handle = (request) => {
        requests.push(`${request.method} ${request.url}`);
        return handle(request);
    };
    const { errors, failed } = captureBrowserErrors(window);
    await startHost();
    const main = await load('script.js');
    const { eventSource, event_types } = await load('scripts/events.js');
    const started = [event_types.APP_READY, event_types.SETTINGS_UPDATED, event_types.EXTENSION_SETTINGS_LOADED]
        .map(event => new Promise(resolve => eventSource.once(event, resolve)));
    window.jQuery.holdReady(false);
    await Promise.race([Promise.all(started), failed]);

    const draft = window.document.getElementById('send_textarea');
    draft.value = '合成网页草稿';
    const chatLength = main.chat.length;
    const { createProvidedNormalSend, NORMAL_SEND_INPUT } = await load('scripts/tauri/generation/normal-send-input.js');
    const provided = createProvidedNormalSend({
        text: '合成发送文本',
        identity: { characterId: 0, chatId: '其他会话' },
    });

    await expect(main.Generate('normal', { [NORMAL_SEND_INPUT]: provided })).rejects.toThrow(/chat changed before send/);
    expect(draft.value).toBe('合成网页草稿');
    expect(main.chat.length).toBe(chatLength);
    expect(requests.some(request => request.includes('/api/backends/chat-completions/'))).toBe(false);
    expect(errors).toEqual([]);
});
