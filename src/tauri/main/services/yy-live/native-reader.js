import { event_types } from '../../../../scripts/events.js';

const TAIL = 50;
const BLOCK_TAGS = new Set(['script', 'iframe', 'object', 'embed']);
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

function parseTag(raw, start) {
    if (raw[start] !== '<') {
        return null;
    }
    let cursor = start + 1;
    if (raw.startsWith('!--', cursor)) {
        const end = raw.indexOf('-->', cursor);
        const close = end < 0 ? raw.length : end + 3;
        return { name: '!--', source: raw.slice(start, close), end: close, selfClosing: true };
    }
    if (raw[cursor] === '/') {
        cursor += 1;
    }
    const nameStart = cursor;
    while (cursor < raw.length && /[A-Za-z0-9]/.test(raw[cursor])) {
        cursor += 1;
    }
    if (cursor === nameStart) {
        return null;
    }
    const name = raw.slice(nameStart, cursor).toLowerCase();
    let quote = '';
    for (; cursor < raw.length; cursor++) {
        const char = raw[cursor];
        if (quote) {
            if (char === quote) {
                quote = '';
            }
            continue;
        }
        if (char === '"' || char === '\'') {
            quote = char;
            continue;
        }
        if (char === '>') {
            const source = raw.slice(start, cursor + 1);
            return {
                name,
                source,
                end: cursor + 1,
                selfClosing: /\/\s*>$/.test(source),
            };
        }
    }
    return null;
}

function indexAfterClose(raw, from, name) {
    const match = new RegExp(`</${name}\\b[^>]*>`, 'i').exec(raw.slice(from));
    if (!match) {
        return raw.length;
    }
    return from + match.index + match[0].length;
}

function stripEventHandlers(source) {
    return source.replace(/\s+on[a-zA-Z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)/g, '');
}

function staticText(source) {
    const raw = typeof source === 'string' ? source : '';
    let rich = false;
    let text = '';
    let cursor = 0;
    while (cursor < raw.length) {
        const mark = raw.indexOf('<', cursor);
        if (mark < 0) {
            text += raw.slice(cursor);
            break;
        }
        text += raw.slice(cursor, mark);
        const tag = parseTag(raw, mark);
        if (!tag) {
            text += '<';
            cursor = mark + 1;
            continue;
        }
        if (tag.name === '!--') {
            if (/<(script|iframe|object|embed)\b/i.test(tag.source)) {
                rich = true;
                cursor = tag.end;
                continue;
            }
        }
        if (BLOCK_TAGS.has(tag.name)) {
            rich = true;
            cursor = tag.selfClosing || tag.name === 'embed'
                ? tag.end
                : indexAfterClose(raw, tag.end, tag.name);
            continue;
        }
        const cleaned = stripEventHandlers(tag.source);
        if (cleaned !== tag.source) {
            rich = true;
        }
        text += cleaned;
        cursor = tag.end;
    }
    return { text, rich };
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

    for (const event of PROJECTION_EVENTS) {
        const listener = () => {
            void refresh();
        };
        eventSource.on(event, listener);
        listeners.push([event, listener]);
    }

    await refresh();
    return true;
}
