import { spawn, spawnSync } from 'node:child_process';
import { realpathSync } from 'node:fs';
import { open, mkdtemp, realpath, rm, stat } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import assert from 'node:assert/strict';

// 不命名为 tests/*.test.mjs，避免 pnpm test:contracts 的 glob 在默认 CI 中拉起本工具。
const MAX_LINE = 8388608;
const HELLO_MS = 5000;
const FRAME_MS = 2000;
const EXIT_MS = 3000;
const SESSION_MS = 20000;
const CHILD_TYPES = new Set(['hello', 'subscribe', 'ack', 'cancel']);
const ROLES = new Set(['user', 'assistant', 'system']);
const REASONS = new Set(['changed', 'cancelled', 'closed']);
const MACHO = new Set([
    'feedface',
    'cefaedfe',
    'feedfacf',
    'cffaedfe',
    'cafebabe',
    'bebafeca',
]);

const PROTOCOL_LINES = [
    '{"v":1,"type":"hello"}',
    '{"v":1,"type":"ready"}',
    '{"v":1,"type":"subscribe"}',
    '{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"角色甲","chatId":"会话甲"},"total":2,"rows":[{"index":0,"author":"甲","text":"上一句","role":"user","rich":false},{"index":1,"author":"乙","text":"下一句","role":"assistant","rich":true}]}',
    '{"v":1,"type":"ack","handle":"h-1","epoch":1,"seq":1}',
    '{"v":1,"type":"snapshot","handle":"h-2","epoch":2,"revision":1,"seq":1,"target":{"kind":"group","id":"群组甲","chatId":"群会话甲"},"total":1,"rows":[{"index":0,"author":"丙","text":"一句","role":"system","rich":false}]}',
    '{"v":1,"type":"snapshot","handle":"h-0","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"角色空","chatId":"空会话"},"total":0,"rows":[]}',
    '{"v":1,"type":"cancel","handle":"h-1","epoch":1}',
    '{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":2,"reason":"cancelled"}',
];

const SAME_SHAPE_ENDS = [
    '{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":2,"reason":"changed"}',
    '{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":2,"reason":"closed"}',
];

function fail(message) {
    const error = new Error(message);
    error.expose = true;
    throw error;
}

function numberTokens(raw) {
    const stripped = raw.replace(/"(?:\\.|[^"\\])*"/g, '""');
    return stripped.match(/-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?/g) ?? [];
}

function assertCanonicalIntegers(raw) {
    for (const token of numberTokens(raw)) {
        if (!/^(?:0|[1-9]\d*)$/.test(token) || !Number.isSafeInteger(Number(token))) {
            fail('整数越界');
        }
    }
}

function exactKeys(value, keys) {
    if (value === null || typeof value !== 'object' || Array.isArray(value)) {
        return false;
    }
    const got = Object.keys(value);
    return got.length === keys.length && keys.every((key) => Object.hasOwn(value, key));
}

function positive(value) {
    return Number.isSafeInteger(value) && value >= 1;
}

function nonnegative(value) {
    return Number.isSafeInteger(value) && value >= 0;
}

function pathLike(value) {
    return value.includes('/') || value.includes('\\') || value.startsWith('~') || /^[A-Za-z]:/.test(value);
}

function validateTarget(target) {
    if (!exactKeys(target, ['kind', 'id', 'chatId'])) {
        fail('target 字段不符');
    }
    if (target.kind !== 'character' && target.kind !== 'group') {
        fail('target.kind 越界');
    }
    for (const key of ['id', 'chatId']) {
        if (typeof target[key] !== 'string' || target[key].length === 0 || pathLike(target[key])) {
            fail('target 标识越界');
        }
    }
}

function validateRows(total, rows) {
    if (!Array.isArray(rows)) {
        fail('rows 类型不符');
    }
    const length = Math.min(total, 50);
    if (rows.length !== length || total < rows.length) {
        fail('rows 长度不符');
    }
    const start = total - length;
    rows.forEach((row, offset) => {
        if (!exactKeys(row, ['index', 'author', 'text', 'role', 'rich'])) {
            fail('row 字段不符');
        }
        if (row.index !== start + offset || !nonnegative(row.index)) {
            fail('index 不连续');
        }
        if (typeof row.author !== 'string' || typeof row.text !== 'string') {
            fail('row 文本类型不符');
        }
        if (!ROLES.has(row.role) || typeof row.rich !== 'boolean') {
            fail('row 枚举不符');
        }
    });
}

function validateFrame(frame) {
    if (!frame || typeof frame !== 'object' || Array.isArray(frame)) {
        fail('帧不是对象');
    }
    if (frame.v !== 1 || typeof frame.type !== 'string') {
        fail('v 或 type 不符');
    }
    if (frame.type === 'hello' || frame.type === 'ready' || frame.type === 'subscribe') {
        if (!exactKeys(frame, ['v', 'type'])) {
            fail('握手帧带有额外字段');
        }
        return frame;
    }
    if (frame.type === 'ack') {
        if (!exactKeys(frame, ['v', 'type', 'handle', 'epoch', 'seq'])) {
            fail('ack 字段不符');
        }
    } else if (frame.type === 'cancel') {
        if (!exactKeys(frame, ['v', 'type', 'handle', 'epoch'])) {
            fail('cancel 字段不符');
        }
    } else if (frame.type === 'end') {
        if (!exactKeys(frame, ['v', 'type', 'handle', 'epoch', 'seq', 'reason']) || !REASONS.has(frame.reason)) {
            fail('end 字段不符');
        }
    } else if (frame.type === 'snapshot') {
        if (!exactKeys(frame, ['v', 'type', 'handle', 'epoch', 'revision', 'seq', 'target', 'total', 'rows'])) {
            fail('snapshot 字段不符');
        }
    } else {
        fail('未知类型');
    }
    if (typeof frame.handle !== 'string' || frame.handle.length === 0 || pathLike(frame.handle)) {
        fail('handle 越界');
    }
    if (!positive(frame.epoch) || (frame.seq !== undefined && !positive(frame.seq))) {
        fail('序号越界');
    }
    if (frame.type === 'snapshot') {
        if (!positive(frame.revision) || !nonnegative(frame.total)) {
            fail('revision 或 total 越界');
        }
        validateTarget(frame.target);
        validateRows(frame.total, frame.rows);
    }
    return frame;
}

function validateBytes(content) {
    if (content.length + 1 > MAX_LINE) {
        fail('超过 8 MiB');
    }
    let text;
    try {
        text = new TextDecoder('utf-8', { fatal: true }).decode(content);
    } catch {
        fail('非法 UTF-8');
    }
    if (text.length === 0 || text.includes('\n') || text.includes('\u0000')) {
        fail('非完整行');
    }
    assertCanonicalIntegers(text);
    let frame;
    try {
        frame = JSON.parse(text);
    } catch {
        fail('JSON 无法解析');
    }
    return validateFrame(frame);
}

function validateLine(line) {
    return validateBytes(Buffer.from(line, 'utf8'));
}

function tailRows(total) {
    const length = Math.min(total, 50);
    const start = total - length;
    const roles = ['user', 'assistant', 'system'];
    const rows = [];
    for (let index = start; index < total; index += 1) {
        rows.push({
            index,
            author: '合成',
            text: `窗口${index}`,
            role: roles[index % 3],
            rich: total > 0 && index === total - 1,
        });
    }
    return rows;
}

function snapshot(handle, epoch, target, total) {
    return {
        v: 1,
        type: 'snapshot',
        handle,
        epoch,
        revision: 1,
        seq: 1,
        target,
        total,
        rows: tailRows(total),
    };
}

function runSamples() {
    let legal = 0;
    for (const line of [...PROTOCOL_LINES, ...SAME_SHAPE_ENDS]) {
        validateLine(line);
        legal += 1;
    }
    const window = snapshot('h-52', 1, { kind: 'character', id: '角色甲', chatId: '会话甲' }, 52);
    validateLine(JSON.stringify(window));
    assert.equal(window.rows.length, 50);
    assert.equal(window.rows[0].index, 2);
    assert.equal(window.rows[49].index, 51);
    assert.equal(window.rows[49].rich, true);
    assert.equal(window.rows[49].text.includes('<script'), false);
    legal += 1;
    validateLine(JSON.stringify(snapshot('h-0', 1, { kind: 'character', id: '角色空', chatId: '空会话' }, 0)));
    legal += 1;

    const rejected = [
        '{"v":1,"type":"hello","extra":true}',
        '{"v":2,"type":"hello"}',
        '{"v":1,"type":"nope"}',
        '{"v":1.5,"type":"hello"}',
        '{"v":1,"type":"ack","handle":"h-1","epoch":0,"seq":1}',
        '{"v":1,"type":"ack","handle":"h-1","epoch":1}',
        '{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"a/b","chatId":"会话甲"},"total":0,"rows":[]}',
        '{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"~a","chatId":"会话甲"},"total":0,"rows":[]}',
        '{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"C:a","chatId":"会话甲"},"total":0,"rows":[]}',
        '{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"角色甲","chatId":"会话甲"},"total":52,"rows":[]}',
        '{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"角色甲","chatId":"会话甲"},"total":2,"rows":[{"index":0,"author":"甲","text":"上一句","role":"user","rich":false},{"index":2,"author":"乙","text":"下一句","role":"assistant","rich":false}]}',
        '{"v":1,"type":"end","handle":"h-1","epoch":1,"seq":2,"reason":"nope"}',
        '{"v":1,"type":"snapshot","handle":"h-1","epoch":1,"revision":1,"seq":1,"target":{"kind":"character","id":"角色甲","chatId":"会话甲"},"total":0,"rows":[],"extra":1}',
        '',
        '[]',
        '{"v":1,"type":"hello"',
    ];
    for (const line of rejected) {
        assert.throws(() => validateLine(line));
    }
    assert.throws(() => validateBytes(Buffer.from([0xff])));
    return { legal, rejected: rejected.length + 1 };
}

function parseArgs(argv) {
    let bin = null;
    for (let index = 0; index < argv.length; index += 1) {
        const arg = argv[index];
        if (arg === '--help' || arg === '-h') {
            return { help: true, bin: null };
        }
        if (arg === '--bin') {
            const value = argv[index + 1];
            if (!value || value.startsWith('--') || bin) {
                fail('缺少 --bin 的路径或重复传入');
            }
            bin = value;
            index += 1;
            continue;
        }
        fail('无法识别的参数');
    }
    return { help: false, bin };
}

function redact(text, home) {
    return text.split(home).join('<home>').slice(0, 2000);
}

async function assertSafeBinary(bin, home) {
    let resolved;
    try {
        resolved = await realpath(bin);
    } catch {
        fail('找不到 --bin 指定的文件');
    }
    if (resolved === home || resolved.startsWith(`${home}${path.sep}`)) {
        fail('二进制位于用户主目录内');
    }
    if (resolved.includes(`${path.sep}native${path.sep}dist${path.sep}`) || resolved.endsWith(`${path.sep}native${path.sep}dist`)) {
        fail('不使用 native/dist 里的二进制');
    }
    if (resolved.endsWith('.app') || resolved.includes('.app/')) {
        fail('不启动应用包');
    }
    const info = await stat(resolved);
    if (!info.isFile() || (info.mode & 0o111) === 0) {
        fail('二进制不是可执行文件');
    }
    const handle = await open(resolved, 'r');
    try {
        const bytes = Buffer.alloc(4);
        await handle.read(bytes, 0, 4, 0);
        if (bytes[0] === 0x23 && bytes[1] === 0x21) {
            fail('拒绝执行脚本');
        }
        if (!MACHO.has(bytes.toString('hex'))) {
            fail('二进制不是 Mach-O');
        }
    } finally {
        await handle.close();
    }
    return resolved;
}

function killGroup(child) {
    if (!child?.pid) {
        return;
    }
    try {
        process.kill(-child.pid, 'SIGKILL');
    } catch {
        // 进程组已经不存在时无需再处理。
    }
    try {
        child.kill('SIGKILL');
    } catch {
        // 进程已经退出时无需再处理。
    }
}

function openPaths(pid) {
    const result = spawnSync('/usr/sbin/lsof', ['-nP', '-Fn', '-p', String(pid)], {
        encoding: 'utf8',
        timeout: 2000,
    });
    if (result.error) {
        fail('lsof 未能执行');
    }
    if (/permission denied|not permitted|Operation not permitted/i.test(result.stderr || '')) {
        fail('lsof 无法读取子进程打开的文件');
    }
    const paths = [];
    for (const line of (result.stdout || '').split('\n')) {
        if (line.startsWith('n')) {
            paths.push(line.slice(1));
        }
    }
    return paths;
}

function coversHome(item, home) {
    const candidates = [item];
    try {
        candidates.push(realpathSync(item));
    } catch {
        // 套接字、已消失的描述符或非文件名按原样比较。
    }
    return candidates.some((candidate) => candidate === home || candidate.startsWith(`${home}${path.sep}`));
}

function assertNoPersonalDir(pid, home) {
    for (const item of openPaths(pid)) {
        if (coversHome(item, home)) {
            fail('子进程打开了用户主目录下的路径');
        }
    }
}

function assertNoListen(pid) {
    const result = spawnSync('/usr/sbin/lsof', ['-nP', '-a', '-p', String(pid), '-iTCP', '-sTCP:LISTEN'], {
        encoding: 'utf8',
        timeout: 2000,
    });
    if (result.error) {
        fail('lsof 未能执行');
    }
    if ((result.stdout || '').trim().length > 0) {
        fail('子进程监听了 TCP');
    }
}

function assertArgs(pid, home) {
    const result = spawnSync('/bin/ps', ['-o', 'args=', '-p', String(pid)], {
        encoding: 'utf8',
        timeout: 2000,
    });
    const args = result.stdout || '';
    if (args.includes(home) || args.includes('-data') || args.includes('com.tauritavern.client') || !args.includes('--tt-stdio')) {
        fail('子进程参数不是单独的 --tt-stdio');
    }
}

function checkLive(pid, home) {
    assertArgs(pid, home);
    assertNoPersonalDir(pid, home);
    assertNoListen(pid);
}

function createReader(stream) {
    const state = {
        buffer: Buffer.alloc(0),
        queue: [],
        waiters: [],
        ended: false,
        failed: null,
    };
    const deliver = (waiter, value, isError) => {
        const index = state.waiters.indexOf(waiter);
        if (index !== -1) {
            state.waiters.splice(index, 1);
        }
        if (isError) {
            waiter.reject(value);
        } else {
            waiter.resolve(value);
        }
    };
    const failReader = (error) => {
        if (!state.failed) {
            state.failed = error;
        }
        for (const waiter of [...state.waiters]) {
            deliver(waiter, state.failed, true);
        }
    };
    const push = (line) => {
        const waiter = state.waiters[0];
        if (waiter) {
            deliver(waiter, line, false);
        } else {
            state.queue.push(line);
        }
    };
    stream.on('data', (chunk) => {
        state.buffer = Buffer.concat([state.buffer, chunk]);
        let newline = state.buffer.indexOf(0x0a);
        while (newline !== -1) {
            push(Buffer.from(state.buffer.subarray(0, newline)));
            state.buffer = state.buffer.subarray(newline + 1);
            newline = state.buffer.indexOf(0x0a);
        }
        if (state.buffer.length >= MAX_LINE) {
            failReader(new Error('超过 8 MiB'));
        }
    });
    stream.on('end', () => {
        state.ended = true;
        if (state.buffer.length > 0) {
            failReader(new Error('非完整行'));
            return;
        }
        for (const waiter of [...state.waiters]) {
            deliver(waiter, null, false);
        }
    });
    stream.on('error', (error) => failReader(error));
    return {
        async line(timeoutMs) {
            if (state.queue.length > 0) {
                return state.queue.shift();
            }
            if (state.failed) {
                throw state.failed;
            }
            if (state.ended) {
                return null;
            }
            return await new Promise((resolve, reject) => {
                const waiter = { resolve, reject };
                const timer = setTimeout(() => {
                    deliver(waiter, new Error('读帧超时'), true);
                }, timeoutMs);
                waiter.resolve = (value) => {
                    clearTimeout(timer);
                    resolve(value);
                };
                waiter.reject = (error) => {
                    clearTimeout(timer);
                    reject(error);
                };
                state.waiters.push(waiter);
            });
        },
        async expect(type, timeoutMs) {
            const line = await this.line(timeoutMs);
            if (line === null) {
                fail('管道在帧完成前关闭');
            }
            const frame = validateBytes(line);
            if (!CHILD_TYPES.has(frame.type)) {
                fail('收到错误方向的帧');
            }
            if (frame.type !== type) {
                fail(`期望 ${type}`);
            }
            return frame;
        },
    };
}

function writeFrame(stdin, frame) {
    const line = JSON.stringify(frame);
    validateLine(line);
    stdin.write(`${line}\n`);
}

async function withChild(bin, home, work) {
    const temp = await mkdtemp(path.join(os.tmpdir(), 'yy-native-e2e-'));
    const child = spawn(bin, ['--tt-stdio'], {
        cwd: temp,
        detached: true,
        stdio: ['pipe', 'pipe', 'pipe'],
        env: {
            PATH: '/usr/bin:/bin:/usr/sbin:/sbin',
            HOME: temp,
            TMPDIR: temp,
            LANG: 'C',
        },
    });
    let stderr = '';
    child.stderr.on('data', (chunk) => {
        if (stderr.length < 2000) {
            stderr += chunk.toString('utf8').slice(0, 2000 - stderr.length);
        }
    });
    child.stdin.on('error', () => {});
    child.stdout.on('error', () => {});
    child.stderr.on('error', () => {});
    const stop = () => killGroup(child);
    process.on('exit', stop);
    const deadline = setTimeout(stop, SESSION_MS);
    try {
        await work({
            child,
            reader: createReader(child.stdout),
            home,
            temp,
        });
    } catch (error) {
        error.stderr = redact(stderr, home);
        throw error;
    } finally {
        clearTimeout(deadline);
        process.off('exit', stop);
        killGroup(child);
        await new Promise((resolve) => {
            if (child.exitCode !== null || child.signalCode !== null) {
                resolve();
                return;
            }
            const timer = setTimeout(resolve, 1000);
            child.once('exit', () => {
                clearTimeout(timer);
                resolve();
            });
        });
        await rm(temp, { recursive: true, force: true });
    }
}

async function waitExit(child) {
    if (child.exitCode !== null || child.signalCode !== null) {
        return;
    }
    await new Promise((resolve, reject) => {
        const timer = setTimeout(() => reject(new Error('断开后未退出')), EXIT_MS);
        child.once('exit', () => {
            clearTimeout(timer);
            resolve();
        });
    });
}

async function runHandshake(bin, home) {
    await withChild(bin, home, async ({ child, reader, home: realHome }) => {
        await reader.expect('hello', HELLO_MS);
        checkLive(child.pid, realHome);
        writeFrame(child.stdin, { v: 1, type: 'ready' });
        await reader.expect('subscribe', FRAME_MS);
        const first = snapshot('h-1', 1, { kind: 'character', id: '角色甲', chatId: '会话甲' }, 52);
        writeFrame(child.stdin, first);
        const ack = await reader.expect('ack', FRAME_MS);
        if (ack.handle !== first.handle || ack.epoch !== first.epoch || ack.seq !== first.seq) {
            fail('ack 与在途 snapshot 不一致');
        }
        checkLive(child.pid, realHome);
        writeFrame(child.stdin, { v: 1, type: 'end', handle: 'h-1', epoch: 1, seq: 2, reason: 'changed' });
        await reader.expect('subscribe', FRAME_MS);
        const second = snapshot('h-2', 2, { kind: 'group', id: '群组甲', chatId: '群会话甲' }, 1);
        writeFrame(child.stdin, second);
        const ack2 = await reader.expect('ack', FRAME_MS);
        if (ack2.handle !== second.handle || ack2.epoch !== second.epoch || ack2.seq !== second.seq) {
            fail('ack 与在途 snapshot 不一致');
        }
        child.stdin.end();
        await waitExit(child);
    });
}

async function runIllegal(bin, home) {
    const illegal = '{"v":1,"type":"nope"}';
    assert.throws(() => validateLine(illegal));
    await withChild(bin, home, async ({ child, reader, home: realHome }) => {
        await reader.expect('hello', HELLO_MS);
        checkLive(child.pid, realHome);
        writeFrame(child.stdin, { v: 1, type: 'ready' });
        await reader.expect('subscribe', FRAME_MS);
        child.stdin.write(`${illegal}\n`);
        await waitExit(child);
    });
}

function help() {
    console.log(`用法:
  node tests/yy-native-e2e/run.mjs
  node tests/yy-native-e2e/run.mjs --bin /tmp/.../yyTavern

无 --bin 时只检查协议样例，不启动子进程。
--bin 必须是用户主目录之外的 Mach-O，参数固定为 --tt-stdio。`);
}

async function main() {
    const args = parseArgs(process.argv.slice(2));
    if (args.help) {
        help();
        return;
    }
    const samples = runSamples();
    console.log(`样例: 合法 ${samples.legal}，拒绝 ${samples.rejected}`);
    console.log('尾窗: total=52 rows=50 index=2..51');
    if (!args.bin) {
        console.log('进程: 未运行，未传入 --bin');
        return;
    }
    const home = await realpath(os.homedir());
    const bin = await assertSafeBinary(args.bin, home);
    await runHandshake(bin, home);
    await runIllegal(bin, home);
    console.log('进程: 握手、52 条尾窗、跨聊天 changed、断开退出、非法帧退出');
}

const invokedDirectly = Boolean(process.argv[1])
    && import.meta.url === pathToFileURL(process.argv[1]).href
    && !process.env.NODE_TEST_CONTEXT;
if (invokedDirectly) {
    main().catch((error) => {
        const detail = error && error.expose ? error.message : (error?.message || '验收失败');
        console.error(detail);
        if (error?.stderr) {
            console.error(error.stderr);
        }
        process.exitCode = 1;
    });
}
