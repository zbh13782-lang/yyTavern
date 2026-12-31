import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const OFFICIAL_IDENTIFIER = 'com.tauritavern.client';
const ISOLATED_IDENTIFIER = 'com.tauritavern.e2e.isolated';

const here = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(here, '../..');
const trackedConfigPath = path.join(repoRoot, 'src-tauri/crates/tauritavern/tauri.conf.json');
const overridePath = path.join(here, 'tauri.isolated.conf.json');

function mergePatch(doc, patch) {
    if (patch === null || typeof patch !== 'object' || Array.isArray(patch)) {
        return patch;
    }
    const base = doc !== null && typeof doc === 'object' && !Array.isArray(doc) ? doc : {};
    const out = { ...base };
    for (const [key, value] of Object.entries(patch)) {
        if (value === null) {
            delete out[key];
            continue;
        }
        if (typeof value === 'object' && !Array.isArray(value)) {
            out[key] = mergePatch(out[key], value);
            continue;
        }
        out[key] = value;
    }
    return out;
}

function fail(message) {
    const error = new Error(message);
    error.expose = true;
    throw error;
}

async function readJson(filePath) {
    const text = await readFile(filePath, 'utf8');
    return JSON.parse(text);
}

async function main() {
    const tracked = await readJson(trackedConfigPath);
    const override = await readJson(overridePath);
    const overrideKeys = Object.keys(override);
    if (overrideKeys.length !== 1 || overrideKeys[0] !== 'identifier') {
        fail('覆盖文件只能包含 identifier');
    }
    if (tracked.identifier !== OFFICIAL_IDENTIFIER) {
        fail('已跟踪的 tauri.conf.json identifier 已离开正式值');
    }
    if (override.identifier !== ISOLATED_IDENTIFIER) {
        fail('覆盖 identifier 与预检约定不一致');
    }
    const merged = mergePatch(tracked, override);
    if (merged.identifier !== ISOLATED_IDENTIFIER || merged.identifier === OFFICIAL_IDENTIFIER) {
        fail('合并后的 identifier 仍是正式值');
    }
    if (merged.app?.windows?.[0]?.label !== 'main') {
        fail('合并改写了主窗口配置');
    }
    console.log(`跟踪配置 identifier: ${tracked.identifier}`);
    console.log(`合并后 identifier: ${merged.identifier}`);
    console.log('进程: 未编译，未启动');
}

const invokedDirectly = Boolean(process.argv[1])
    && import.meta.url === pathToFileURL(process.argv[1]).href
    && !process.env.NODE_TEST_CONTEXT;
if (invokedDirectly) {
    main().catch((error) => {
        console.error(error && error.expose ? error.message : '预检失败');
        process.exitCode = 1;
    });
}
