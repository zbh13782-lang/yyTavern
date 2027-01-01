import { event_types } from '../../../../scripts/events.js';
import { isTopLevelDrawerOpen } from '../../../../scripts/drawers.js';

const TAIL = 50;
const RICH_TEXT_PLACEHOLDER = '交互内容留在 TT';
const PROJECTION_EVENTS = [
    event_types.CHAT_CHANGED,
    event_types.MESSAGE_EDITED,
    event_types.MESSAGE_UPDATED,
    event_types.MESSAGE_DELETED,
    event_types.USER_MESSAGE_RENDERED,
    event_types.CHARACTER_MESSAGE_RENDERED,
    event_types.MESSAGE_SWIPED,
    event_types.MORE_MESSAGES_LOADED,
];

function readLiveSession() {
    const getContext = globalThis.SillyTavern?.getContext;
    if (typeof getContext !== 'function') {
        return null;
    }
    const context = getContext();
    if (!context) {
        return null;
    }
    return {
        selectedGroup: context.groupId,
        groups: context.groups,
        thisChid: context.characterId,
        characters: context.characters,
        chat: context.chat,
    };
}

function isOpaqueId(value) {
    if (typeof value !== 'string' || value.length === 0) {
        return false;
    }
    if (value === '.' || value === '..') {
        return false;
    }
    if (value.includes('/') || value.includes('\\') || value.includes('~')) {
        return false;
    }
    return !/^[A-Za-z]:/.test(value);
}

function sessionFromState(state) {
    const messages = Array.isArray(state.chat) ? state.chat : [];
    const selectedGroup = state.selectedGroup;
    if (selectedGroup != null && selectedGroup !== '') {
        const group = (state.groups ?? []).find(item => item?.id == selectedGroup);
        const chatId = group?.chat_id == null ? '' : String(group.chat_id);
        return {
            target: targetOf('group', String(selectedGroup), chatId),
            messages,
        };
    }
    const character = (state.characters ?? [])[state.thisChid];
    if (!character) {
        return { target: null, messages };
    }
    const id = typeof character.avatar === 'string' ? character.avatar : '';
    const chatId = typeof character.chat === 'string' ? character.chat : '';
    return { target: targetOf('character', id, chatId), messages };
}

function targetOf(kind, id, chatId) {
    if (!isOpaqueId(id) || !isOpaqueId(chatId)) {
        return null;
    }
    return { kind, id, chatId };
}

function roleOf(message) {
    if (message?.is_user) {
        return 'user';
    }
    if (message?.is_system || message?.role === 'system' || message?.role === 'tool') {
        return 'system';
    }
    return 'assistant';
}

function displayText(message) {
    const display = message?.extra?.display_text;
    if (typeof display === 'string' && display.length > 0) {
        return display;
    }
    return typeof message?.mes === 'string' ? message.mes : '';
}

function isConfirmedStaticText(raw) {
    for (let index = 0; index < raw.length; index++) {
        if (raw[index] !== '<') {
            continue;
        }
        const next = raw[index + 1];
        if (next === undefined || next === '=' || /\s/.test(next) || /[0-9]/.test(next)) {
            continue;
        }
        return false;
    }
    return true;
}

function staticText(source) {
    const raw = typeof source === 'string' ? source : '';
    if (isConfirmedStaticText(raw)) {
        return { text: raw, rich: false };
    }
    return { text: RICH_TEXT_PLACEHOLDER, rich: true };
}

function buildProjection(session) {
    if (!session.target) {
        return null;
    }
    const total = session.messages.length;
    const start = Math.max(0, total - TAIL);
    const rows = [];
    for (let index = start; index < total; index++) {
        const message = session.messages[index] ?? {};
        const { text, rich } = staticText(displayText(message));
        rows.push({
            index,
            author: typeof message.name === 'string' ? message.name : '',
            text,
            role: roleOf(message),
            rich,
        });
    }
    return { target: session.target, total, rows };
}

export function createYyProjectionPublisher({
    invoke,
    eventSource,
    readSession = readLiveSession,
}) {
    let stopped = false;
    let ticket = 0;
    let inFlight = false;
    let published = false;
    let pending;
    let chain = Promise.resolve();
    const listeners = [];

    function stop() {
        stopped = true;
        pending = undefined;
        for (const [event, listener] of listeners) {
            eventSource.removeListener(event, listener);
        }
        listeners.length = 0;
    }

    async function drain() {
        while (pending !== undefined && !stopped) {
            const projection = pending;
            pending = undefined;
            inFlight = true;
            let ok = false;
            try {
                ok = await invoke('yy_publish_projection', { projection });
            } catch {
                ok = false;
            }
            inFlight = false;
            if (ok !== true) {
                stop();
                return;
            }
            if (projection !== null) {
                published = true;
            }
        }
    }

    function enqueue(projection) {
        if (stopped) {
            return chain;
        }
        if (projection === null && !published && pending === undefined && !inFlight) {
            return chain;
        }
        pending = projection;
        chain = chain.then(() => drain());
        return chain;
    }

    async function refresh() {
        const mine = ++ticket;
        let state = null;
        try {
            state = await readSession();
        } catch {
            return;
        }
        if (mine !== ticket || stopped || state == null) {
            return;
        }
        await enqueue(buildProjection(sessionFromState(state)));
    }

    async function start() {
        for (const event of PROJECTION_EVENTS) {
            const listener = () => {
                void refresh();
            };
            eventSource.on(event, listener);
            listeners.push([event, listener]);
        }
        await refresh();
    }

    return { start, stop, refresh };
}

export async function startYyNativeReader({
    platform,
    invoke,
    eventSource,
    readSession = readLiveSession,
}) {
    if (platform !== 'macos') {
        return false;
    }
    let enabled = false;
    try {
        enabled = await invoke('yy_native_reader_enabled');
    } catch {
        return false;
    }
    if (enabled !== true) {
        return false;
    }

    const publisher = createYyProjectionPublisher({ invoke, eventSource, readSession });
    await publisher.start();
    return true;
}

const EXTENSIONS_OPENER = '.drawer-opener[data-target="extensions-settings-button"]';

function requestedTarget(value) {
    if (!value || typeof value !== 'object' || Array.isArray(value)) {
        return null;
    }
    const keys = Object.keys(value);
    if (keys.length !== 3 || keys.some(key => key !== 'kind' && key !== 'id' && key !== 'chatId')) {
        return null;
    }
    if (value.kind !== 'character' && value.kind !== 'group') {
        return null;
    }
    return targetOf(value.kind, value.id, value.chatId);
}

function sameTarget(left, right) {
    return left.kind === right.kind && left.id === right.id && left.chatId === right.chatId;
}

function chatFailure(message, code, cause) {
    const error = cause === undefined ? new Error(message) : new Error(message, { cause });
    error.code = code;
    return error;
}

export async function requireCurrentChat(target, { readSession = readLiveSession } = {}, use = chat => chat) {
    const expected = requestedTarget(target);
    if (!expected) {
        throw chatFailure('扩展抽屉目标无效', 'invalid-target');
    }
    let state;
    try {
        state = readSession();
        if (typeof state?.then === 'function') {
            state = await state;
        }
    } catch (error) {
        throw chatFailure('无法读取当前会话', 'unreadable', error);
    }
    if (state == null || typeof state !== 'object') {
        throw chatFailure('当前没有会话', 'absent');
    }
    const current = sessionFromState(state).target;
    if (!current || !sameTarget(current, expected)) {
        throw chatFailure('当前聊天已经不是该目标', 'mismatch');
    }
    return use({
        target: current,
        sendIdentity: {
            groupId: current.kind === 'group' ? current.id : null,
            characterId: current.kind === 'group' ? null : (state.thisChid ?? null),
            chatId: current.chatId,
        },
    });
}

export async function openCurrentExtensionsDrawer(target, {
    readSession = readLiveSession,
    document = globalThis.document,
    open = true,
} = {}) {
    await requireCurrentChat(target, { readSession });
    if (!open) {
        return;
    }
    const opener = typeof document?.querySelector === 'function'
        ? document.querySelector(EXTENSIONS_OPENER)
        : null;
    if (!opener || typeof opener.click !== 'function') {
        throw chatFailure('找不到扩展抽屉开关', 'missing-opener');
    }
    opener.click();
}


const EXTENSIONS_DRAWER_ID = 'extensions-settings-button';
const EXTENSIONS_PANEL_ID = 'rm_extensions_block';
const DRAWER_STATE_CHANGE = 'tt-drawer-state-change';

export function isExtensionsDrawerOpen(document = globalThis.document) {
    const panel = document?.getElementById?.(EXTENSIONS_PANEL_ID) ?? null;
    return Boolean(panel && isTopLevelDrawerOpen(panel)
        && panel.classList.contains('openDrawer')
        && !panel.classList.contains('closedDrawer'));
}

export async function openExtensionsDrawerAndWait({
    document = globalThis.document,
    timeoutMs = 2000,
} = {}) {
    const panel = document?.getElementById?.(EXTENSIONS_PANEL_ID) ?? null;
    if (!panel) {
        throw chatFailure('找不到扩展抽屉面板', 'missing-opener');
    }
    if (isExtensionsDrawerOpen(document)) {
        return 'open';
    }
    const opener = typeof document?.querySelector === 'function'
        ? document.querySelector(EXTENSIONS_OPENER)
        : null;
    if (!opener || typeof opener.click !== 'function') {
        throw chatFailure('找不到扩展抽屉开关', 'missing-opener');
    }
    const drawer = document.getElementById(EXTENSIONS_DRAWER_ID) ?? null;
    if (drawer?.classList?.contains('resizing') || panel.classList.contains('resizing')) {
        throw chatFailure('扩展抽屉正在调整', 'resizing');
    }

    let settled = false;
    let finish;
    const wait = new Promise((resolve) => {
        finish = resolve;
    });
    const settle = (outcome) => {
        if (settled) {
            return;
        }
        settled = true;
        clearTimeout(timer);
        panel.removeEventListener(DRAWER_STATE_CHANGE, onChange);
        observer?.disconnect();
        finish(outcome);
    };
    const onChange = () => {
        if (isExtensionsDrawerOpen(document)) {
            settle('open');
        }
    };
    const observer = typeof MutationObserver === 'function'
        ? new MutationObserver(onChange)
        : null;
    observer?.observe(panel, { attributes: true, attributeFilter: ['class'] });
    panel.addEventListener(DRAWER_STATE_CHANGE, onChange);
    const timer = setTimeout(() => settle('timeout'), timeoutMs);

    try {
        opener.click();
    } catch {
        settle('error');
    }
    if (isExtensionsDrawerOpen(document)) {
        settle('open');
    }
    return await wait;
}
