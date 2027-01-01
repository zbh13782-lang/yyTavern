import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { chromium } from 'playwright';

const ORIGIN = 'http://yy-actions.test';
const PAGE = `<!doctype html>
<html>
<body>
<textarea id="send_textarea">网页草稿</textarea>
<form id="file_form"><input id="file_form_input" type="file"></form>
<div id="extensions-settings-button" class="drawer">
  <div class="drawer-toggle"><div class="drawer-icon closedIcon"></div></div>
  <div id="rm_extensions_block" class="drawer-content closedDrawer"></div>
</div>
<button type="button" class="drawer-opener" data-target="extensions-settings-button">Extensions</button>
<script type="module">
import { createYyV2ActionRunner } from '/src/tauri/main/services/yy-live/actions.js';
import { withGeneration } from '/src/scripts/tauri/generation/normal-send-input.js';
import { getTopLevelDrawerPanel, isTopLevelDrawerOpen, setTopLevelDrawerOpen } from '/src/scripts/drawers.js';

const harness = { ready: false, clicks: 0, reads: 0, opened: 0, presents: 0, clicksAtPresent: null, generates: 0, fileReads: 0, switchOnPresent: false, delayOpenMs: 0, switchOnOpen: false };
let state = {
    selectedGroup: null,
    groups: [],
    thisChid: 0,
    characters: [{ avatar: '角色甲.png', chat: '会话甲' }],
    chat: [],
};
document.addEventListener('click', (event) => {
    harness.clicks += 1;
    const opener = event.target instanceof Element ? event.target.closest('.drawer-opener') : null;
    if (!opener) return;
    const drawer = document.getElementById(opener.getAttribute('data-target') ?? '');
    const toggle = drawer?.querySelector('.drawer-toggle');
    const panel = getTopLevelDrawerPanel(toggle);
    if (!panel || isTopLevelDrawerOpen(panel) || drawer.classList.contains('resizing')) return;
    const finishOpen = () => {
        if (harness.switchOnOpen) {
            state = {
                selectedGroup: null,
                groups: [],
                thisChid: 0,
                characters: [{ avatar: '角色乙.png', chat: '会话乙' }],
                chat: [],
            };
        }
        setTopLevelDrawerOpen(panel, true);
        harness.opened += 1;
    };
    if (harness.delayOpenMs > 0) {
        setTimeout(finishOpen, harness.delayOpenMs);
        return;
    }
    finishOpen();
}, true);
const runner = createYyV2ActionRunner({
    readSession: async () => {
        harness.reads += 1;
        return state;
    },
    present: async () => {
        harness.presents += 1;
        harness.clicksAtPresent = harness.clicks;
        if (harness.switchOnPresent) {
            state = {
                selectedGroup: null,
                groups: [],
                thisChid: 0,
                characters: [{ avatar: '角色乙.png', chat: '会话乙' }],
                chat: [],
            };
        }
        return true;
    },
    generate: async (type, options) => {
        harness.generates += 1;
        await withGeneration(type, options, false, async (owner) => {
            owner?.attachController(new AbortController());
        });
    },
    stopGeneration: owner => owner ? owner.stop() : false,
});
window.harness = harness;
window.run = (action) => runner.run(action);
harness.ready = true;
</script>
</body>
</html>
`;

const characterTarget = { kind: 'character', id: '角色甲.png', chatId: '会话甲' };

function sourceUrl(pathname) {
    if (!pathname.startsWith('/src/') || !pathname.endsWith('.js')) {
        return null;
    }
    const parts = pathname.slice(1).split('/');
    if (parts.some(part => part === '' || part === '.' || part === '..')) {
        return null;
    }
    return new URL(parts.join('/'), new URL('../', import.meta.url));
}

let browser;

test.before(async () => {
    browser = await chromium.launch({ headless: true });
});

test.after(async () => {
    await browser?.close();
});

async function openPage() {
    const page = await browser.newPage();
    const seen = [];
    await page.route('**/*', async (route) => {
        const url = new URL(route.request().url());
        seen.push(url.pathname);
        if (url.origin !== ORIGIN) {
            await route.abort();
            return;
        }
        if (url.pathname === '/page.html') {
            await route.fulfill({ contentType: 'text/html; charset=utf-8', body: PAGE });
            return;
        }
        const file = sourceUrl(url.pathname);
        if (!file) {
            await route.abort();
            return;
        }
        await route.fulfill({
            contentType: 'text/javascript; charset=utf-8',
            body: await readFile(file, 'utf8'),
        });
    });
    const errors = [];
    page.on('pageerror', (error) => errors.push(error.message));
    await page.goto(`${ORIGIN}/page.html`);
    await page.waitForFunction(() => window.harness?.ready === true);
    assert.deepEqual(errors, []);
    return { page, seen };
}

async function panelClass(page) {
    return page.locator('#rm_extensions_block').getAttribute('class');
}

test('openExtensions reviews twice and a switched session does not open', async () => {
    const { page, seen } = await openPage();
    try {
        const opened = await page.evaluate(async (target) => {
            const receipt = await window.run({ actionId: 'open-1', action: 'openExtensions', target });
            return { receipt, harness: { ...window.harness } };
        }, characterTarget);
        assert.deepEqual(opened.receipt, { actionId: 'open-1', status: 'accepted' });
        assert.equal(opened.harness.clicksAtPresent, 0);
        assert.equal(opened.harness.clicks, 1);
        assert.equal(opened.harness.opened, 1);
        assert.equal(await panelClass(page), 'drawer-content openDrawer');

        const again = await page.evaluate(async (target) => {
            const receipt = await window.run({ actionId: 'open-2', action: 'openExtensions', target });
            return { receipt, harness: { ...window.harness } };
        }, characterTarget);
        assert.equal(again.receipt.status, 'accepted');
        assert.equal(again.harness.opened, 1);
        assert.equal(await panelClass(page), 'drawer-content openDrawer');

        await page.evaluate(() => {
            const panel = document.getElementById('rm_extensions_block');
            panel.classList.remove('openDrawer');
            panel.classList.add('closedDrawer');
            window.harness.switchOnPresent = true;
        });
        const moved = await page.evaluate(async (target) => {
            const receipt = await window.run({ actionId: 'open-3', action: 'openExtensions', target });
            return { receipt, clicks: window.harness.clicks, opened: window.harness.opened };
        }, characterTarget);
        assert.deepEqual(moved.receipt, { actionId: 'open-3', status: 'rejected', reason: 'identity' });
        assert.equal(moved.clicks, again.harness.clicks);
        assert.equal(moved.opened, 1);
        assert.equal(await panelClass(page), 'drawer-content closedDrawer');
        assert.equal(await page.evaluate(() => window.__TAURITAVERN__), undefined);
        assert.equal(seen.some(path => path.endsWith('/script.js')), false);
    } finally {
        await page.close();
    }
});

test('send does not read the file input or clear the textarea', async () => {
    const { page } = await openPage();
    const directory = await mkdtemp(join(tmpdir(), 'yy-actions-'));
    const file = join(directory, 'pending.txt');
    try {
        await writeFile(file, 'pending');
        await page.locator('#file_form_input').setInputFiles(file);
        await page.evaluate(() => {
            const input = document.getElementById('file_form_input');
            const descriptor = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'files');
            Object.defineProperty(input, 'files', {
                configurable: true,
                get() {
                    window.harness.fileReads += 1;
                    return descriptor.get.call(input);
                },
            });
        });
        const result = await page.evaluate(async (target) => {
            const receipt = await window.run({ actionId: 'send-1', action: 'send', target, text: '原生一句' });
            const input = document.getElementById('file_form_input');
            const descriptor = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'files');
            return {
                receipt,
                draft: document.getElementById('send_textarea').value,
                fileReads: window.harness.fileReads,
                generates: window.harness.generates,
                files: descriptor.get.call(input).length,
            };
        }, characterTarget);
        assert.equal(result.receipt.status, 'rejected');
        assert.equal(result.receipt.reason, 'unavailable');
        assert.equal(result.receipt.generation, undefined);
        assert.equal(JSON.stringify(result.receipt).includes('原生一句'), false);
        assert.equal(result.draft, '网页草稿');
        assert.equal(result.fileReads, 0);
        assert.equal(result.generates, 1);
        assert.equal(result.files, 1);
    } finally {
        await page.close();
        await rm(directory, { recursive: true, force: true });
    }
});


test('openExtensions waits for an asynchronous drawer open and rejects a target change during the wait', async () => {
    const { page } = await openPage();
    try {
        await page.evaluate(() => {
            window.harness.delayOpenMs = 30;
        });
        const opened = await page.evaluate(async (target) => {
            const receipt = await window.run({ actionId: 'open-delay', action: 'openExtensions', target });
            return { receipt, harness: { ...window.harness } };
        }, characterTarget);
        assert.deepEqual(opened.receipt, { actionId: 'open-delay', status: 'accepted' });
        assert.equal(opened.harness.clicks, 1);
        assert.equal(opened.harness.opened, 1);
        assert.equal(await panelClass(page), 'drawer-content openDrawer');
    } finally {
        await page.close();
    }

    const movedPage = await openPage();
    try {
        await movedPage.page.evaluate(() => {
            window.harness.delayOpenMs = 30;
            window.harness.switchOnOpen = true;
        });
        const moved = await movedPage.page.evaluate(async (target) => {
            const receipt = await window.run({ actionId: 'open-moved', action: 'openExtensions', target });
            return { receipt, harness: { ...window.harness } };
        }, characterTarget);
        assert.deepEqual(moved.receipt, { actionId: 'open-moved', status: 'rejected', reason: 'identity' });
        assert.equal(moved.harness.clicks, 1);
    } finally {
        await movedPage.page.close();
    }
});
