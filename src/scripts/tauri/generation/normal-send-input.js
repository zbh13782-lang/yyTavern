/**
 * Normal-send text is either read live from the composer or supplied with the
 * chat identity captured at acquisition time. Processing must not clear a draft
 * it does not own, must not read or reset that draft's pending files, and must
 * not apply a supplied text after that chat changes.
 */

export class ChatChangedBeforeSendError extends Error {
    /**
     * @param {ChatIdentity} expected
     * @param {ChatIdentity} actual
     */
    constructor(expected, actual) {
        super(`chat changed before send: expected ${formatChatIdentity(expected)}, actual ${formatChatIdentity(actual)}`);
        this.name = 'ChatChangedBeforeSendError';
        this.expected = expected;
        this.actual = actual;
    }
}

/**
 * @typedef {object} ChatIdentity
 * @property {string|null} groupId
 * @property {string|null} characterId
 * @property {string|null} chatId
 */

/**
 * @typedef {object} ProvidedNormalSend
 * @property {'provided'} source
 * @property {string} text
 * @property {ChatIdentity} identity
 */

const providedSends = new WeakSet();

/** @type {symbol} */
export const NORMAL_SEND_INPUT = Symbol('normalSendInput');

/**
 * @param {{ groupId?: unknown, characterId?: unknown, chatId?: unknown }} [identity]
 * @returns {ChatIdentity}
 */
export function captureChatIdentity({ groupId = null, characterId = null, chatId = null } = {}) {
    const group = groupId == null || groupId === '' ? null : String(groupId);
    const character = group != null || characterId == null || characterId === '' ? null : String(characterId);
    const chat = chatId == null || chatId === '' ? null : String(chatId);
    return { groupId: group, characterId: character, chatId: chat };
}

/**
 * @param {ChatIdentity} identity
 * @returns {string}
 */
function formatChatIdentity(identity) {
    const owner = identity.groupId != null ? `group:${identity.groupId}` : `character:${identity.characterId}`;
    return `${owner} chat:${identity.chatId}`;
}

/**
 * @param {ChatIdentity} left
 * @param {ChatIdentity} right
 * @returns {boolean}
 */
export function sameChatIdentity(left, right) {
    return left.groupId === right.groupId
        && left.characterId === right.characterId
        && left.chatId === right.chatId;
}

/**
 * Webpage chat input treats trimmed text that starts with "/" as a slash command.
 * @param {string} text
 * @returns {boolean}
 */
export function isChatInputSlashCommand(text) {
    return typeof text === 'string' && text.trim().startsWith('/');
}

/**
 * @param {{ text: string, identity: { groupId?: unknown, characterId?: unknown, chatId?: unknown } }} input
 * @returns {ProvidedNormalSend}
 */
export function createProvidedNormalSend({ text, identity } = {}) {
    if (typeof text !== 'string') {
        throw new TypeError('provided normal send text must be a string');
    }
    // Captured slash commands run against the shared composer. /send calls sendMessageAsUser
    // and consumes pending files; /gen, /ask, and /trigger clear #send_textarea.
    // v1 rejects every such command before Generate. Slash commands get their own input context later.
    if (isChatInputSlashCommand(text)) {
        throw new TypeError('provided normal send does not accept slash commands');
    }
    const captured = Object.freeze(captureChatIdentity(identity));
    if (captured.chatId == null || (captured.groupId == null && captured.characterId == null)) {
        throw new TypeError('provided normal send requires a chat id and an owner');
    }
    const send = Object.freeze({
        source: 'provided',
        text,
        identity: captured,
    });
    providedSends.add(send);
    return send;
}

/**
 * @param {object|null|undefined} options
 * @returns {ProvidedNormalSend|null}
 */
export function readNormalSendInput(options) {
    if (options == null) {
        return null;
    }
    const value = options[NORMAL_SEND_INPUT];
    if (value == null) {
        return null;
    }
    if (!providedSends.has(value)) {
        throw new TypeError('normal send input was not created by createProvidedNormalSend');
    }
    return value;
}

/**
 * @param {ProvidedNormalSend|null} provided
 * @param {{ type?: string, dryRun?: boolean, depth?: number, groupId?: unknown }} context
 */
export function assertProvidedNormalSendApplicable(provided, { type, dryRun = false, depth = 0, groupId = null } = {}) {
    if (!provided) {
        return;
    }
    if (dryRun) {
        throw new TypeError('provided normal send does not apply to dry run');
    }
    if (depth) {
        throw new TypeError('provided normal send does not apply to tool recursion');
    }
    // Webpage continue has no provided text: an empty composer is what selects that type.
    // A captured continue would pass the non-empty text into sendMessageAsUser before continuing.
    if (type !== 'normal') {
        throw new TypeError(`provided normal send does not apply to ${type}`);
    }
    if (groupId) {
        throw new TypeError('provided normal send does not apply to group chats');
    }
}

/**
 * @param {ProvidedNormalSend} provided
 * @param {{ groupId?: unknown, characterId?: unknown, chatId?: unknown }} currentIdentity
 */
export function assertProvidedSendStillCurrent(provided, currentIdentity) {
    const actual = Object.freeze(captureChatIdentity(currentIdentity));
    if (!sameChatIdentity(provided.identity, actual)) {
        throw new ChatChangedBeforeSendError(provided.identity, actual);
    }
}

/**
 * Command stage. Composer text is read now and is not cleared here.
 * Provided text does not own the composer draft, so slash execution must not clear it.
 * @param {{
 *   provided: ProvidedNormalSend|null,
 *   currentIdentity: { groupId?: unknown, characterId?: unknown, chatId?: unknown },
 *   readComposer: () => unknown,
 * }} input
 * @returns {{ text: string, slashClearsComposer: boolean }}
 */
export function resolveNormalSendCommandInput({ provided, currentIdentity, readComposer }) {
    if (!provided) {
        return {
            text: String(readComposer()),
            slashClearsComposer: true,
        };
    }
    assertProvidedSendStillCurrent(provided, currentIdentity);
    return {
        text: provided.text,
        slashClearsComposer: false,
    };
}

/**
 * User-message stage. Only composer-owned text clears the draft.
 * @param {{
 *   provided: ProvidedNormalSend|null,
 *   currentIdentity: { groupId?: unknown, characterId?: unknown, chatId?: unknown },
 *   readComposer: () => unknown,
 * }} input
 * @returns {{ text: string, clearComposer: boolean, attachPendingFiles: boolean }}
 */
export function resolveNormalSendUserText({ provided, currentIdentity, readComposer }) {
    if (!provided) {
        return {
            text: String(readComposer()),
            clearComposer: true,
            attachPendingFiles: true,
        };
    }
    assertProvidedSendStillCurrent(provided, currentIdentity);
    return {
        text: provided.text,
        clearComposer: false,
        attachPendingFiles: false,
    };
}

/**
 * Whether this send consumes the webpage file draft.
 * A provided send passes false and does not touch #file_form_input.
 * hasPendingFileAttachment always reads, and chats.js imports script.js, so this module cannot call it.
 * When attachPendingFiles is true, the check matches that helper.
 * @param {boolean} attachPendingFiles
 * @returns {boolean}
 */
export function normalSendHasPendingComposerFile(attachPendingFiles) {
    if (!attachPendingFiles) {
        return false;
    }
    const fileInput = document.getElementById('file_form_input');
    if (!(fileInput instanceof HTMLInputElement)) {
        return false;
    }
    return fileInput.files.length > 0;
}

const acceptanceWatchers = new WeakMap();
export const GENERATION_OWNER = Symbol('generationOwner');

let activeCalls = 0;
let currentOwner = null;

export function generationBusy() {
    return activeCalls > 0;
}

export class ProvidedGeneration {
    controller = null;
    stream = null;
    calls = 0;

    attachController(controller) {
        this.controller = controller;
    }

    attachStream(stream) {
        this.stream = stream;
    }

    detachStream(stream) {
        if (this.stream === stream) {
            this.stream = null;
        }
    }

    availability() {
        if (!this.calls || !this.controller || this.controller.signal.aborted) {
            return 'unavailable';
        }
        if (currentOwner !== this) {
            return 'generation';
        }
        return 'accepted';
    }

    stop() {
        const status = this.availability();
        if (status !== 'accepted') {
            return status;
        }
        this.controller.abort('Clicked stop button');
        this.stream?.onStopStreaming();
        return 'accepted';
    }
}

// A continuation can outlive the call that launched it. Only explicit descendants share ownership.
export async function withGeneration(type, options, dryRun, run) {
    const owner = options?.[GENERATION_OWNER];
    if (owner) {
        if (!owner.calls) {
            currentOwner = owner;
        }
        owner.calls++;
    } else if (!dryRun && type !== 'quiet') {
        currentOwner = null;
    }
    activeCalls++;
    try {
        return await run(owner ?? null);
    } finally {
        activeCalls--;
        if (owner && --owner.calls === 0) {
            owner.controller = null;
            owner.stream = null;
            if (currentOwner === owner) {
                currentOwner = null;
            }
        }
    }
}

/**
 * @param {ProvidedNormalSend} provided
 * @param {(message: unknown) => void} notify
 */
export function watchProvidedSendAcceptance(provided, notify) {
    if (typeof notify !== 'function') {
        throw new TypeError('provided send acceptance notify must be a function');
    }
    if (acceptanceWatchers.has(provided)) {
        throw new Error('provided send acceptance is already watched');
    }
    acceptanceWatchers.set(provided, notify);
}

/**
 * Called only for the provided send whose sendMessageAsUser has emitted message_sent.
 * A webpage send has no watcher and does not notify a captured send.
 * @param {ProvidedNormalSend} provided
 * @param {unknown} message
 */
export function noteProvidedSendAccepted(provided, message) {
    const notify = acceptanceWatchers.get(provided);
    if (typeof notify !== 'function') {
        return;
    }
    acceptanceWatchers.delete(provided);
    notify(message);
}
