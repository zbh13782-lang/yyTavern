import { createChannel } from '../../../../tauri-bridge.js';
import { createYyProjectionPublisher } from './native-reader.js';
import { createYyV2ActionRunner } from './actions.js';

/**
 * Binds the single v2 action channel and starts the v2-only projection publisher.
 * Returns false when v2 is not enabled, the page is not main, or the connection
 * already has a binding; callers do not retry without restarting the app.
 * @param {{
 *   platform?: string,
 *   invoke: (command: string, args?: object) => Promise<any>,
 *   eventSource: { on: Function, removeListener: Function },
 *   channelFactory?: (onmessage: (action: any) => void) => any,
 *   loadScript?: () => Promise<any>,
 *   readSession?: () => unknown,
 *   createRunner?: typeof createYyV2ActionRunner,
 *   document?: Document,
 * }} deps
 */
export async function startYyV2Page({
    platform = 'macos',
    invoke,
    eventSource,
    channelFactory = createChannel,
    loadScript = () => import('../../../../script.js'),
    readSession,
    createRunner = createYyV2ActionRunner,
    document = globalThis.document,
} = {}) {
    if (platform !== 'macos' || typeof invoke !== 'function') {
        return false;
    }

    let runner = null;
    const pending = [];
    let draining = false;
    async function drain() {
        if (draining || !runner) {
            return;
        }
        draining = true;
        try {
            while (pending.length > 0) {
                const action = pending.shift();
                try {
                    const receipt = await runner.run(action);
                    if (!receipt || typeof receipt.status !== 'string') {
                        continue;
                    }
                    await invoke('yy_v2_result', { result: receipt });
                } catch (error) {
                    console.error('[TauriTavern] Native reader v2 result:', error);
                }
            }
        } finally {
            draining = false;
        }
    }
    const deliver = (action) => {
        pending.push(action);
        void drain();
    };

    let channel;
    try {
        channel = channelFactory(deliver);
    } catch {
        return false;
    }
    let bound;
    try {
        bound = await invoke('yy_v2_bind', { toPage: channel });
    } catch {
        return false;
    }
    if (bound !== true) {
        return false;
    }

    let main;
    try {
        main = await loadScript();
    } catch (error) {
        console.error('[TauriTavern] Native reader v2 script:', error);
        return false;
    }
    runner = createRunner({
        readSession,
        document,
        present: (actionId) => invoke('yy_v2_present', { actionId }),
        generate: main.Generate,
        stopGeneration: main.stopGeneration,
    });
    void drain();

    const publisher = createYyProjectionPublisher({ invoke, eventSource, readSession });
    await publisher.start();
    return true;
}
