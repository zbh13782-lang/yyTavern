import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import { chromium } from 'playwright';

const ORIGIN = 'http://yy-live.test';
const PAGE = `<!doctype html>
<html>
<body>
<div id="extensions-settings-button" class="drawer">
  <div class="drawer-toggle"><div class="drawer-icon closedIcon"></div></div>
  <div id="rm_extensions_block" class="drawer-content closedDrawer"></div>
</div>
<button type="button" class="drawer-opener" data-target="sys-settings-button">API</button>
<button type="button" class="drawer-opener" data-target="extensions-settings-button">Extensions</button>
<script type="module">
import { openCurrentExtensionsDrawer } from '/src/tauri/main/services/yy-live/native-reader.js';
import { getTopLevelDrawerPanel, isTopLevelDrawerOpen, setTopLevelDrawerOpen } from '/src/scripts/drawers.js';

const harness = { ready: false, clicks: 0, reads: 0, opened: 0 };
document.addEventListener('click', (event) => {
    harness.clicks += 1;
    const opener = event.target instanceof Element ? event.target.closest('.drawer-opener') : null;
    if (!opener) return;
    const drawer = document.getElementById(opener.getAttribute('data-target') ?? '');
    const toggle = drawer?.querySelector('.drawer-toggle');
    const panel = getTopLevelDrawerPanel(toggle);
    if (!panel || isTopLevelDrawerOpen(panel) || drawer.classList.contains('resizing')) return;
    setTopLevelDrawerOpen(panel, true);
    harness.opened += 1;
}, true);
window.harness = harness;
window.openDrawer = (target, state) => openCurrentExtensionsDrawer(target, {
    readSession: async () => {
        harness.reads += 1;
        return state;
    },
});
window.openUnreadable = (target) => openCurrentExtensionsDrawer(target, {
    readSession: async () => {
        throw new Error('读取中断');
    },
});
harness.ready = true;
</script>
</body>
</html>
`;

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

function characterState(avatar = '角色甲.png', chat = '会话甲') {
    return {
        selectedGroup: null,
        groups: [],
        thisChid: 0,
        characters: [{ avatar, chat }],
        chat: [{ name: '甲', mes: '合成' }],
    };
}

const characterTarget = { kind: 'character', id: '角色甲.png', chatId: '会话甲' };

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

async function outcome(page, target, state) {
    return page.evaluate(async ({ nextTarget, nextState }) => {
        const before = structuredClone(nextState);
        try {
            await window.openDrawer(nextTarget, nextState);
            return { ok: true, before, after: nextState, harness: { ...window.harness } };
        } catch (error) {
            return {
                ok: false,
                message: error instanceof Error ? error.message : String(error),
                before,
                after: nextState,
                harness: { ...window.harness },
            };
        }
    }, { nextTarget: target, nextState: state });
}

test('matching character session clicks the extensions opener and opens the drawer', async () => {
    const { page, seen } = await openPage();
    try {
        const result = await outcome(page, characterTarget, characterState());
        assert.equal(result.ok, true);
        assert.equal(result.harness.clicks, 1);
        assert.equal(result.harness.reads, 1);
        assert.equal(result.harness.opened, 1);
        assert.equal(await panelClass(page), 'drawer-content openDrawer');
        assert.deepEqual(result.after, result.before);
        assert.equal(await page.evaluate(() => window.__TAURITAVERN__), undefined);
        assert.equal(seen.some(path => path.endsWith('/script.js')), false);
    } finally {
        await page.close();
    }
});

test('an open extensions drawer stays open', async () => {
    const { page } = await openPage();
    try {
        await page.locator('#rm_extensions_block').evaluate((panel) => {
            panel.classList.add('openDrawer');
            panel.classList.remove('closedDrawer');
        });
        const result = await outcome(page, characterTarget, characterState());
        assert.equal(result.ok, true);
        assert.equal(result.harness.clicks, 1);
        assert.equal(result.harness.opened, 0);
        assert.equal(await panelClass(page), 'drawer-content openDrawer');
    } finally {
        await page.close();
    }
});

test('a switched session is rejected without a click or a chat change', async () => {
    const { page } = await openPage();
    try {
        const state = characterState('角色乙.png', '会话乙');
        const result = await outcome(page, characterTarget, state);
        assert.equal(result.ok, false);
        assert.equal(result.message, '当前聊天已经不是该目标');
        assert.equal(result.harness.clicks, 0);
        assert.equal(await panelClass(page), 'drawer-content closedDrawer');
        assert.deepEqual(result.after, result.before);
    } finally {
        await page.close();
    }
});

test('a character target is rejected while a group is selected', async () => {
    const { page } = await openPage();
    try {
        const state = {
            selectedGroup: '群甲',
            groups: [{ id: '群甲', chat_id: '群会话' }],
            thisChid: 0,
            characters: [{ avatar: '角色甲.png', chat: '会话甲' }],
            chat: [],
        };
        const result = await outcome(page, characterTarget, state);
        assert.equal(result.ok, false);
        assert.equal(result.message, '当前聊天已经不是该目标');
        assert.equal(result.harness.clicks, 0);
        const opened = await outcome(page, { kind: 'group', id: '群甲', chatId: '群会话' }, state);
        assert.equal(opened.ok, true);
        assert.equal(opened.harness.clicks, 1);
        assert.equal(await panelClass(page), 'drawer-content openDrawer');
    } finally {
        await page.close();
    }
});

test('a missing extensions opener fails and does not click another drawer', async () => {
    const { page } = await openPage();
    try {
        await page.locator('.drawer-opener[data-target="extensions-settings-button"]').evaluate((node) => node.remove());
        const result = await outcome(page, characterTarget, characterState());
        assert.equal(result.ok, false);
        assert.equal(result.message, '找不到扩展抽屉开关');
        assert.equal(result.harness.clicks, 0);
        assert.equal(result.harness.reads, 1);
        assert.equal(await panelClass(page), 'drawer-content closedDrawer');
    } finally {
        await page.close();
    }
});

test('selector, script, and path targets fail before reading the session', async () => {
    const { page } = await openPage();
    try {
        const state = characterState();
        const rejected = [
            '#extensions-settings-button',
            { selector: '.drawer-opener' },
            { kind: 'character', id: '角色甲.png', chatId: '会话甲', code: 'alert(1)' },
            { kind: 'character', id: '../角色甲.png', chatId: '会话甲' },
            { kind: 'channel', id: '角色甲.png', chatId: '会话甲' },
        ];
        for (const target of rejected) {
            const result = await outcome(page, target, state);
            assert.equal(result.ok, false, JSON.stringify(target));
            assert.equal(result.message, '扩展抽屉目标无效');
        }
        const harness = await page.evaluate(() => ({ ...window.harness }));
        assert.equal(harness.clicks, 0);
        assert.equal(harness.reads, 0);
        assert.equal(await panelClass(page), 'drawer-content closedDrawer');
    } finally {
        await page.close();
    }
});

test('a missing session fails without a click', async () => {
    const { page } = await openPage();
    try {
        const absent = await outcome(page, characterTarget, null);
        assert.equal(absent.ok, false);
        assert.equal(absent.message, '当前没有会话');
        const broken = await page.evaluate(async (target) => {
            try {
                await window.openUnreadable(target);
                return { ok: true };
            } catch (error) {
                return { ok: false, message: error instanceof Error ? error.message : String(error) };
            }
        }, characterTarget);
        assert.equal(broken.ok, false);
        assert.equal(broken.message, '无法读取当前会话');
        const harness = await page.evaluate(() => window.harness.clicks);
        assert.equal(harness, 0);
    } finally {
        await page.close();
    }
});
