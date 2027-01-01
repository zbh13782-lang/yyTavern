import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

async function importFresh() {
    const modulePath = path.join(REPO_ROOT, 'src/scripts/tauri/generation/normal-send-input.js');
    return import(`${pathToFileURL(modulePath).href}?t=${Date.now()}-${Math.random()}`);
}

function writeIdentity(dir, identity) {
    fs.writeFileSync(path.join(dir, 'chat-identity.json'), `${JSON.stringify(identity)}\n`);
}

function readIdentity(dir) {
    return JSON.parse(fs.readFileSync(path.join(dir, 'chat-identity.json'), 'utf8'));
}

function writeDraft(dir, text) {
    fs.writeFileSync(path.join(dir, 'composer-draft.txt'), text);
}

function readDraft(dir) {
    return fs.readFileSync(path.join(dir, 'composer-draft.txt'), 'utf8');
}

/**
 * Same stage order as GenerateInternal: command read, optional slash clear,
 * stop when the text is a slash command, otherwise user-message read and clear.
 */
function runNormalSend(api, dir, provided) {
    const draftPath = path.join(dir, 'composer-draft.txt');
    const acceptedPath = path.join(dir, 'accepted-text.txt');
    const readComposer = () => fs.readFileSync(draftPath, 'utf8');
    const command = api.resolveNormalSendCommandInput({
        provided,
        currentIdentity: readIdentity(dir),
        readComposer,
    });
    if (command.text.trim().startsWith('/') && command.slashClearsComposer) {
        fs.writeFileSync(draftPath, '');
    }
    if (command.text.trim().startsWith('/')) {
        return { stopped: true, command };
    }
    const user = api.resolveNormalSendUserText({
        provided,
        currentIdentity: readIdentity(dir),
        readComposer,
    });
    if (user.clearComposer) {
        fs.writeFileSync(draftPath, '');
    }
    fs.writeFileSync(acceptedPath, user.text);
    return { stopped: false, command, user };
}

test('composer send reads the draft twice, then clears it', async () => {
    const api = await importFresh();
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'yy-normal-send-'));
    try {
        writeIdentity(dir, { groupId: null, characterId: '7', chatId: 'main.jsonl' });
        writeDraft(dir, 'first');
        const draftPath = path.join(dir, 'composer-draft.txt');
        const reads = [];
        const command = api.resolveNormalSendCommandInput({
            provided: null,
            currentIdentity: readIdentity(dir),
            readComposer: () => {
                const text = fs.readFileSync(draftPath, 'utf8');
                reads.push(text);
                return text;
            },
        });
        assert.equal(command.text, 'first');
        assert.equal(command.slashClearsComposer, true);
        assert.equal(readDraft(dir), 'first');

        writeDraft(dir, 'second {{user}}');
        const user = api.resolveNormalSendUserText({
            provided: null,
            currentIdentity: readIdentity(dir),
            readComposer: () => {
                const text = fs.readFileSync(draftPath, 'utf8');
                reads.push(text);
                return text;
            },
        });
        assert.deepEqual(reads, ['first', 'second {{user}}']);
        assert.equal(user.text, 'second {{user}}');
        assert.equal(user.clearComposer, true);
        assert.equal(user.attachPendingFiles, true);
        if (user.clearComposer) {
            fs.writeFileSync(draftPath, '');
        }
        fs.writeFileSync(path.join(dir, 'accepted-text.txt'), user.text);
        assert.equal(readDraft(dir), '');
        assert.equal(fs.readFileSync(path.join(dir, 'accepted-text.txt'), 'utf8'), 'second {{user}}');
    } finally {
        fs.rmSync(dir, { recursive: true, force: true });
    }
});

test('composer slash command clears the draft and does not accept a user message', async () => {
    const api = await importFresh();
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'yy-normal-send-'));
    try {
        writeIdentity(dir, { characterId: 3, chatId: 'main.jsonl' });
        writeDraft(dir, '/setvar key=x');
        const result = runNormalSend(api, dir, null);
        assert.equal(result.stopped, true);
        assert.equal(result.command.slashClearsComposer, true);
        assert.equal(readDraft(dir), '');
        assert.equal(fs.existsSync(path.join(dir, 'accepted-text.txt')), false);
    } finally {
        fs.rmSync(dir, { recursive: true, force: true });
    }
});

test('provided send keeps the composer draft and the captured text', async () => {
    const api = await importFresh();
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'yy-normal-send-'));
    try {
        const identity = { groupId: null, characterId: 0, chatId: 'main.jsonl' };
        writeIdentity(dir, identity);
        writeDraft(dir, 'unsent draft');
        const provided = api.createProvidedNormalSend({
            text: 'from native {{user}}',
            identity,
        });
        const options = { [api.NORMAL_SEND_INPUT]: provided, messageText: 'ignored' };
        assert.equal(api.readNormalSendInput(options), provided);
        assert.equal(api.readNormalSendInput({ messageText: 'ignored' }), null);

        const result = runNormalSend(api, dir, api.readNormalSendInput(options));
        assert.equal(result.stopped, false);
        assert.equal(result.command.slashClearsComposer, false);
        assert.equal(result.user.clearComposer, false);
        assert.equal(result.user.attachPendingFiles, false);
        assert.equal(result.user.text, 'from native {{user}}');
        assert.equal(readDraft(dir), 'unsent draft');
        assert.equal(fs.readFileSync(path.join(dir, 'accepted-text.txt'), 'utf8'), 'from native {{user}}');
    } finally {
        fs.rmSync(dir, { recursive: true, force: true });
    }
});

test('provided slash command is rejected before generation and leaves the draft', async () => {
    const api = await importFresh();
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'yy-normal-send-'));
    try {
        const identity = { characterId: '4', chatId: 'main.jsonl' };
        writeIdentity(dir, identity);
        writeDraft(dir, 'keep this draft');
        for (const text of ['/echo hi', '  /send note.txt', '/gen', '/ask', '/trigger', '/']) {
            assert.equal(api.isChatInputSlashCommand(text), true);
            assert.throws(
                () => api.createProvidedNormalSend({ text, identity }),
                /slash commands/,
            );
        }
        assert.equal(api.isChatInputSlashCommand('hello /not'), false);
        assert.equal(api.isChatInputSlashCommand(''), false);
        assert.equal(api.isChatInputSlashCommand('   '), false);
        const provided = api.createProvidedNormalSend({ text: 'hello /not', identity });
        assert.equal(provided.text, 'hello /not');
        const empty = api.createProvidedNormalSend({ text: '', identity });
        assert.equal(empty.text, '');
        assert.equal(readDraft(dir), 'keep this draft');
        assert.equal(fs.existsSync(path.join(dir, 'accepted-text.txt')), false);
    } finally {
        fs.rmSync(dir, { recursive: true, force: true });
    }
});

test('provided send refuses when the chat file or owner changed', async () => {
    const api = await importFresh();
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'yy-normal-send-'));
    try {
        const identity = { characterId: '4', chatId: 'main.jsonl' };
        writeIdentity(dir, identity);
        writeDraft(dir, 'keep this draft');
        const provided = api.createProvidedNormalSend({ text: 'hello', identity });

        writeIdentity(dir, { characterId: '4', chatId: 'other.jsonl' });
        assert.throws(
            () => runNormalSend(api, dir, provided),
            (error) => error instanceof api.ChatChangedBeforeSendError
                && error.expected.chatId === 'main.jsonl'
                && error.actual.chatId === 'other.jsonl',
        );
        assert.equal(readDraft(dir), 'keep this draft');
        assert.equal(fs.existsSync(path.join(dir, 'accepted-text.txt')), false);

        writeIdentity(dir, identity);
        const command = api.resolveNormalSendCommandInput({
            provided,
            currentIdentity: readIdentity(dir),
            readComposer: () => readDraft(dir),
        });
        assert.equal(command.text, 'hello');
        writeIdentity(dir, { characterId: '9', chatId: 'main.jsonl' });
        assert.throws(
            () => api.resolveNormalSendUserText({
                provided,
                currentIdentity: readIdentity(dir),
                readComposer: () => readDraft(dir),
            }),
            (error) => error instanceof api.ChatChangedBeforeSendError
                && error.actual.characterId === '9',
        );
        assert.equal(readDraft(dir), 'keep this draft');

        writeIdentity(dir, { groupId: 'group-1', characterId: '4', chatId: 'main.jsonl' });
        assert.throws(
            () => api.assertProvidedSendStillCurrent(provided, readIdentity(dir)),
            (error) => error instanceof api.ChatChangedBeforeSendError && error.actual.groupId === 'group-1',
        );
        assert.equal(readDraft(dir), 'keep this draft');
    } finally {
        fs.rmSync(dir, { recursive: true, force: true });
    }
});

test('provided send rejects forged input, missing identity, groups, and non-composer generation types', async () => {
    const api = await importFresh();
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'yy-normal-send-'));
    try {
        writeDraft(dir, 'draft');
        const forged = {
            source: 'provided',
            text: 'forged',
            identity: { groupId: null, characterId: '1', chatId: 'main.jsonl' },
        };
        assert.throws(
            () => api.readNormalSendInput({ [api.NORMAL_SEND_INPUT]: forged }),
            /createProvidedNormalSend/,
        );
        assert.throws(
            () => api.createProvidedNormalSend({ text: 'x', identity: { characterId: '1' } }),
            /chat id and an owner/,
        );
        assert.throws(
            () => api.createProvidedNormalSend({ text: 1, identity: { characterId: '1', chatId: 'main.jsonl' } }),
            /must be a string/,
        );

        const provided = api.createProvidedNormalSend({
            text: '',
            identity: { characterId: '1', chatId: 'main.jsonl' },
        });
        assert.throws(
            () => api.assertProvidedNormalSendApplicable(provided, { type: 'normal', groupId: 'group-1' }),
            /group chats/,
        );
        assert.throws(
            () => api.assertProvidedNormalSendApplicable(provided, { type: 'continue' }),
            /continue/,
        );
        assert.throws(
            () => api.assertProvidedNormalSendApplicable(provided, { type: 'impersonate' }),
            /impersonate/,
        );
        assert.doesNotThrow(() => api.assertProvidedNormalSendApplicable(provided, { type: 'normal' }));
        assert.doesNotThrow(() => api.assertProvidedNormalSendApplicable(null, { type: 'continue' }));
        assert.throws(
            () => api.assertProvidedNormalSendApplicable(provided, { type: 'normal', dryRun: true }),
            /dry run/,
        );
        assert.throws(
            () => api.assertProvidedNormalSendApplicable(provided, { type: 'normal', depth: 1 }),
            /tool recursion/,
        );
        assert.doesNotThrow(() => api.assertProvidedNormalSendApplicable(null, {
            type: 'regenerate',
            dryRun: true,
            depth: 2,
            groupId: 'group-1',
        }));
        assert.equal(readDraft(dir), 'draft');
    } finally {
        fs.rmSync(dir, { recursive: true, force: true });
    }
});

test('pending composer file is read only when the send owns the draft', async () => {
    const api = await importFresh();
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'yy-normal-send-file-'));
    const filePath = path.join(dir, 'note.txt');
    fs.writeFileSync(filePath, 'webpage attachment');
    const { chromium } = await import('playwright');
    const browser = await chromium.launch({ headless: true });
    try {
        const page = await browser.newPage();
        await page.setContent(`<!DOCTYPE html>
            <form id="file_form" class="wide100p">
                <input id="file_form_input" type="file" multiple hidden>
                <span class="file_name"></span>
            </form>`);
        await page.locator('#file_form_input').setInputFiles(filePath);
        await page.evaluate(() => {
            const input = document.getElementById('file_form_input');
            const form = document.getElementById('file_form');
            const descriptor = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'files');
            let reads = 0;
            let resets = 0;
            Object.defineProperty(input, 'files', {
                configurable: true,
                get() {
                    reads += 1;
                    return descriptor.get.call(this);
                },
            });
            form.addEventListener('reset', () => {
                resets += 1;
                form.classList.add('displayNone');
            });
            window.__composerFileProbe = () => ({
                reads,
                resets,
                length: descriptor.get.call(input).length,
                name: descriptor.get.call(input)[0]?.name ?? '',
                className: form.className,
            });
        });

        const skipped = await page.evaluate(api.normalSendHasPendingComposerFile, false);
        const afterSkip = await page.evaluate(() => window.__composerFileProbe());
        assert.equal(skipped, false);
        assert.equal(afterSkip.reads, 0);
        assert.equal(afterSkip.resets, 0);
        assert.equal(afterSkip.length, 1);
        assert.equal(afterSkip.name, 'note.txt');
        assert.equal(afterSkip.className, 'wide100p');

        const owned = await page.evaluate(api.normalSendHasPendingComposerFile, true);
        const afterRead = await page.evaluate(() => window.__composerFileProbe());
        assert.equal(owned, true);
        assert.equal(afterRead.reads, 1);
        assert.equal(afterRead.resets, 0);
        assert.equal(afterRead.length, 1);
        assert.equal(afterRead.name, 'note.txt');
        assert.equal(afterRead.className, 'wide100p');

        await page.evaluate(() => {
            document.getElementById('file_form_input').remove();
        });
        const missingOwned = await page.evaluate(api.normalSendHasPendingComposerFile, true);
        const missingSkipped = await page.evaluate(api.normalSendHasPendingComposerFile, false);
        assert.equal(missingOwned, false);
        assert.equal(missingSkipped, false);
    } finally {
        await browser.close();
        fs.rmSync(dir, { recursive: true, force: true });
    }
});

test('quiet, dry run, and tool recursion keep the provided generation stop owner', async () => {
    const api = await importFresh();
    const owner = new api.ProvidedGeneration();
    const parentController = new AbortController();
    const childController = new AbortController();
    const stream = { stopped: 0, onStopStreaming() { this.stopped += 1; } };
    let stopStatus;
    await api.withGeneration('normal', { [api.GENERATION_OWNER]: owner }, false, async (active) => {
        assert.equal(active, owner);
        active.attachController(parentController);
        await api.withGeneration('quiet', {}, false, async (quietOwner) => {
            assert.equal(quietOwner, null);
            assert.equal(api.generationBusy(), true);
        });
        await api.withGeneration('normal', {}, true, async (dryOwner) => {
            assert.equal(dryOwner, null);
        });
        await api.withGeneration('normal', { [api.GENERATION_OWNER]: owner }, false, async (recursive) => {
            assert.equal(recursive, owner);
            recursive.attachController(childController);
            recursive.attachStream(stream);
            stopStatus = owner.stop();
        });
    });
    assert.equal(stopStatus, 'accepted');
    assert.equal(childController.signal.aborted, true);
    assert.equal(parentController.signal.aborted, false);
    assert.equal(stream.stopped, 1);
    assert.equal(api.generationBusy(), false);
    assert.equal(owner.stop(), 'unavailable');
});

test('an independent user-level generation revokes an older provided stop owner', async () => {
    const api = await importFresh();
    const owner = new api.ProvidedGeneration();
    const oldController = new AbortController();
    const newController = new AbortController();
    let releaseNew;
    const newDone = new Promise((resolve) => {
        releaseNew = resolve;
    });
    let oldStatus;
    await api.withGeneration('normal', { [api.GENERATION_OWNER]: owner }, false, async (active) => {
        active.attachController(oldController);
        const independent = api.withGeneration('normal', {}, false, async () => {
            await newDone;
        });
        await Promise.resolve();
        oldStatus = owner.stop();
        assert.equal(api.generationBusy(), true);
        releaseNew();
        await independent;
    });
    assert.equal(oldStatus, 'generation');
    assert.equal(oldController.signal.aborted, false);
    assert.equal(newController.signal.aborted, false);
});
