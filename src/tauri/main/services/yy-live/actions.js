import {
    ChatChangedBeforeSendError,
    NORMAL_SEND_INPUT,
    createProvidedNormalSend,
    GENERATION_OWNER,
    ProvidedGeneration,
    generationBusy,
    isChatInputSlashCommand,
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
 *   stopGeneration?: (owner: ProvidedGeneration) => string,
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
    let sending = false;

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
        const reserved = !sending && !generationBusy();
        if (reserved) {
            sending = true;
        }
        const gate = createGate();
        async function send() {
            try {
                await requireCurrentChat(action.target, { readSession }, async chat => {
                    if (!reserved || generationBusy() || chat.target.kind === 'group' || action.text === '' || typeof generate !== 'function') {
                        gate.settle(rejected(actionId, 'unavailable'));
                        return;
                    }
                    if (isChatInputSlashCommand(action.text)) {
                        gate.settle(rejected(actionId, 'command'));
                        return;
                    }
                    const provided = createProvidedNormalSend({ text: action.text, identity: chat.sendIdentity });
                    const generation = allocateGeneration();
                    const owner = new ProvidedGeneration();
                    watchProvidedSendAcceptance(provided, () => {
                        acceptedGenerations.set(generation, { owner, target: chat.target, stopped: false });
                        gate.settle({ actionId, status: 'accepted', generation });
                    });
                    await generate('normal', { [NORMAL_SEND_INPUT]: provided, [GENERATION_OWNER]: owner });
                });
                gate.settle(rejected(actionId, 'unavailable'));
            } catch (error) {
                if (!gate.settled) {
                    if (error instanceof ChatChangedBeforeSendError) {
                        gate.settle(rejected(actionId, 'identity'));
                    } else if (['invalid-target', 'unreadable', 'absent', 'mismatch'].includes(error?.code)) {
                        gate.settle(failure(actionId, error));
                    } else {
                        gate.settle(rejected(actionId, 'unavailable'));
                    }
                }
            } finally {
                if (reserved) {
                    sending = false;
                }
            }
        }
        void send();
        return gate.promise;
    }

    async function executeStop(action, actionId) {
        const generation = action.generation;
        try {
            return await requireCurrentChat(action.target, { readSession }, ({ target }) => {
                const entry = acceptedGenerations.get(generation);
                if (target.kind === 'group' || !entry) {
                    return rejected(actionId, 'unavailable', generation);
                }
                if (entry.target.id !== target.id || entry.target.chatId !== target.chatId) {
                    return rejected(actionId, 'identity', generation);
                }
                if (!entry.stopped) {
                    if (typeof stopGeneration !== 'function') {
                        return rejected(actionId, 'unavailable', generation);
                    }
                    const status = stopGeneration(entry.owner);
                    if (status !== 'accepted') {
                        return rejected(actionId, status === 'generation' ? status : 'unavailable', generation);
                    }
                    entry.stopped = true;
                }
                return { actionId, status: 'accepted', generation };
            });
        } catch (error) {
            const receipt = failure(actionId, error);
            return receipt.discarded ? receipt : rejected(actionId, receipt.reason, generation);
        }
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
