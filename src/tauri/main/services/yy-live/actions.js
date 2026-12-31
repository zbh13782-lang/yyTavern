import {
    ChatChangedBeforeSendError,
    NORMAL_SEND_INPUT,
    createProvidedNormalSend,
    currentGenerationEpoch,
    isChatInputSlashCommand,
    providedGenerationEpoch,
    watchProvidedSendAcceptance,
} from '../../../../scripts/tauri/generation/normal-send-input.js';
import { openCurrentExtensionsDrawer, requireCurrentChat } from './native-reader.js';

const OPEN_KEYS = ['actionId', 'action', 'target'];
const SEND_KEYS = ['actionId', 'action', 'target', 'text'];
const STOP_KEYS = ['actionId', 'action', 'target', 'generation'];

function exactKeys(value, keys) {
    const present = Object.keys(value);
    if (present.length !== keys.length) {
        return false;
    }
    return keys.every(key => Object.prototype.hasOwnProperty.call(value, key));
}

function isGeneration(value) {
    return Number.isSafeInteger(value) && value > 0;
}

function discarded(actionId) {
    return actionId === undefined ? { discarded: true } : { actionId, discarded: true };
}

function rejected(actionId, reason, generation) {
    const receipt = { actionId, status: 'rejected', reason };
    if (generation != null) {
        receipt.generation = generation;
    }
    return receipt;
}

function createGate() {
    let settled = false;
    let resolve;
    const promise = new Promise((done) => {
        resolve = done;
    });
    return {
        promise,
        get settled() {
            return settled;
        },
        settle(value) {
            if (settled) {
                return;
            }
            settled = true;
            resolve(value);
        },
    };
}

function failure(actionId, error) {
    const code = error && error.code;
    if (code === 'invalid-target') {
        return discarded(actionId);
    }
    if (code === 'unreadable' || code === 'absent' || code === 'mismatch') {
        return rejected(actionId, 'identity');
    }
    if (code === 'missing-opener') {
        return rejected(actionId, 'unavailable');
    }
    throw error;
}

/**
 * Page consumer for the three v2 actions. generate and stopGeneration are injected
 * after APP_READY; this module does not import script.js or call yy_v2_bind.
 * @param {{
 *   readSession?: () => Promise<unknown>,
 *   present?: () => Promise<unknown>|unknown,
 *   generate?: (type: string, options: object) => Promise<unknown>|unknown,
 *   stopGeneration?: () => void,
 *   document?: Document,
 * }} deps
 */
export function createYyV2ActionRunner({
    readSession,
    present,
    generate,
    stopGeneration,
    document,
} = {}) {
    const completed = new Map();
    const inflight = new Set();
    const acceptedGenerations = new Map();
    let nextGeneration = 1;

    function allocateGeneration() {
        if (!Number.isSafeInteger(nextGeneration)) {
            throw new Error('generation counter exhausted');
        }
        const generation = nextGeneration;
        nextGeneration += 1;
        return generation;
    }

    function parse(action) {
        if (!action || typeof action !== 'object' || Array.isArray(action)) {
            return { receipt: discarded(undefined) };
        }
        if (typeof action.actionId !== 'string' || action.actionId.length === 0) {
            return { receipt: discarded(undefined) };
        }
        const actionId = action.actionId;
        const keys = action.action === 'openExtensions'
            ? OPEN_KEYS
            : action.action === 'send'
                ? SEND_KEYS
                : action.action === 'stop'
                    ? STOP_KEYS
                    : null;
        if (!keys || !exactKeys(action, keys)) {
            return { actionId, receipt: discarded(actionId) };
        }
        if (action.action === 'send' && typeof action.text !== 'string') {
            return { actionId, receipt: discarded(actionId) };
        }
        if (action.action === 'stop' && !isGeneration(action.generation)) {
            return { actionId, receipt: discarded(actionId) };
        }
        return { actionId, action };
    }

    async function loadChat(target, actionId) {
        try {
            return await requireCurrentChat(target, { readSession });
        } catch (error) {
            return { receipt: failure(actionId, error) };
        }
    }

    async function executeOpen(action, actionId) {
        const drawerOptions = { readSession, document };
        try {
            await openCurrentExtensionsDrawer(action.target, { ...drawerOptions, open: false });
        } catch (error) {
            return failure(actionId, error);
        }
        if (typeof present !== 'function') {
            return rejected(actionId, 'unavailable');
        }
        try {
            await present();
        } catch {
            return rejected(actionId, 'unavailable');
        }
        try {
            await openCurrentExtensionsDrawer(action.target, drawerOptions);
        } catch (error) {
            return failure(actionId, error);
        }
        return { actionId, status: 'accepted' };
    }

    async function executeSend(action, actionId) {
        if (action.text === '') {
            return rejected(actionId, 'unavailable');
        }
        if (isChatInputSlashCommand(action.text)) {
            return rejected(actionId, 'command');
        }
        const chat = await loadChat(action.target, actionId);
        if (chat.receipt) {
            return chat.receipt;
        }
        if (chat.target.kind === 'group') {
            return rejected(actionId, 'unavailable');
        }
        if (typeof generate !== 'function') {
            return rejected(actionId, 'unavailable');
        }
        let provided;
        try {
            provided = createProvidedNormalSend({ text: action.text, identity: chat.sendIdentity });
        } catch (error) {
            if (error instanceof ChatChangedBeforeSendError) {
                return rejected(actionId, 'identity');
            }
            return rejected(actionId, 'unavailable');
        }
        const generation = allocateGeneration();
        const gate = createGate();
        watchProvidedSendAcceptance(provided, () => {
            acceptedGenerations.set(generation, {
                epoch: providedGenerationEpoch(provided),
                stopped: false,
            });
            gate.settle({ actionId, status: 'accepted', generation });
        });
        const finished = Promise.resolve()
            .then(() => generate('normal', { [NORMAL_SEND_INPUT]: provided }))
            .then(() => {
                gate.settle(rejected(actionId, 'unavailable'));
            })
            .catch((error) => {
                if (gate.settled) {
                    return;
                }
                const reason = error instanceof ChatChangedBeforeSendError ? 'identity' : 'unavailable';
                gate.settle(rejected(actionId, reason));
            });
        try {
            return await gate.promise;
        } finally {
            void finished;
        }
    }

    async function executeStop(action, actionId) {
        const generation = action.generation;
        const chat = await loadChat(action.target, actionId);
        if (chat.receipt) {
            if (chat.receipt.discarded) {
                return chat.receipt;
            }
            return rejected(actionId, chat.receipt.reason, generation);
        }
        if (chat.target.kind === 'group') {
            return rejected(actionId, 'unavailable', generation);
        }
        const entry = acceptedGenerations.get(generation);
        if (!entry) {
            return rejected(actionId, 'unavailable', generation);
        }
        if (entry.epoch !== currentGenerationEpoch()) {
            return rejected(actionId, 'generation', generation);
        }
        if (entry.stopped) {
            return { actionId, status: 'accepted', generation };
        }
        if (typeof stopGeneration !== 'function') {
            return rejected(actionId, 'unavailable', generation);
        }
        stopGeneration();
        entry.stopped = true;
        return { actionId, status: 'accepted', generation };
    }

    async function execute(action, actionId) {
        if (action.action === 'openExtensions') {
            return executeOpen(action, actionId);
        }
        if (action.action === 'send') {
            return executeSend(action, actionId);
        }
        return executeStop(action, actionId);
    }

    return {
        async run(action) {
            const parsed = parse(action);
            if (parsed.receipt && parsed.actionId === undefined) {
                return parsed.receipt;
            }
            if (parsed.receipt) {
                if (inflight.has(parsed.actionId)) {
                    return { actionId: parsed.actionId, suppressed: true };
                }
                if (completed.has(parsed.actionId)) {
                    return completed.get(parsed.actionId);
                }
                completed.set(parsed.actionId, parsed.receipt);
                return parsed.receipt;
            }
            if (inflight.has(parsed.actionId)) {
                return { actionId: parsed.actionId, suppressed: true };
            }
            if (completed.has(parsed.actionId)) {
                return completed.get(parsed.actionId);
            }
            inflight.add(parsed.actionId);
            try {
                const receipt = await execute(parsed.action, parsed.actionId);
                completed.set(parsed.actionId, receipt);
                return receipt;
            } finally {
                inflight.delete(parsed.actionId);
            }
        },
    };
}
