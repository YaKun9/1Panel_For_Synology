import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import ts from 'typescript';
import * as Vue from 'vue';

const source = readFileSync(new URL('../src/composables/usePlatform.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, {
    compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.CommonJS },
});

function mountPlatform(t) {
    const currentNode = Vue.ref('local');
    const requests = [];
    const http = {
        get(url, _, { headers, signal }) {
            const { promise, resolve, reject } = Promise.withResolvers();
            // Allow late replies even after cancellation to exercise stale-response handling.
            requests.push({ url, node: headers.CurrentNode, signal, resolve, reject });
            return promise;
        },
    };
    const modules = {
        vue: Vue,
        '@/api': { __esModule: true, default: http },
        '@/composables/useGlobalStore': { useGlobalStore: () => ({ currentNode }) },
    };
    const api = {};
    new Function('require', 'exports', outputText)((name) => modules[name], api);

    const consumers = [];
    const Consumer = {
        setup() {
            consumers.push(api.usePlatform());
            return () => null;
        },
    };
    const renderer = Vue.createRenderer({
        createElement: () => ({}),
        createComment: () => ({}),
        insert() {},
        remove() {},
    });
    const app = renderer.createApp({
        setup() {
            api.providePlatform();
            return () => Vue.h('div', [Vue.h(Consumer), Vue.h(Consumer)]);
        },
    });
    app.mount({});
    t.after(() => app.unmount());
    return { currentNode, requests, consumers, platform: consumers[0] };
}

test('one layout shares a single probe and respects DSM restrictions, including missing capabilities', async (t) => {
    const { platform, consumers, requests } = mountPlatform(t);
    assert.equal(consumers.length, 2);
    assert.equal(consumers[1], platform);
    assert.equal(requests.length, 1);
    assert.equal(requests[0].url, '/hosts/platform');
    assert.equal(requests[0].node, 'local');
    assert.equal(platform.platformReady.value, false);
    assert.equal(platform.supports('virtualMachine'), false);

    requests[0].resolve({ data: { id: 'synology', capabilities: { dockerDaemonWrite: false } } });
    await Vue.nextTick();
    assert.equal(platform.platformReady.value, true);
    assert.equal(platform.isSynology.value, true);
    assert.equal(platform.supports('dockerDaemonWrite'), false);
    assert.equal(platform.supports('virtualMachine'), false);
});

test('switching nodes clears Linux permissions immediately and ignores late successes and failures', async (t) => {
    const { currentNode, platform, requests } = mountPlatform(t);
    requests[0].resolve({ data: { id: 'linux', capabilities: { virtualMachine: true, diskWrite: false } } });
    await Vue.nextTick();
    assert.equal(platform.isSynology.value, false);
    assert.equal(platform.supports('virtualMachine'), true);
    assert.equal(platform.supports('diskWrite'), false);
    assert.equal(platform.supports('hostFirewall'), true);

    currentNode.value = 'remote';
    assert.equal(platform.platformReady.value, false);
    assert.equal(platform.supports('virtualMachine'), false);
    currentNode.value = 'another';
    currentNode.value = 'nas';
    assert.deepEqual(
        requests.map((r) => r.node),
        ['local', 'remote', 'another', 'nas'],
    );
    assert.equal(requests[1].signal.aborted, true);
    assert.equal(requests[2].signal.aborted, true);
    requests[3].resolve({ data: { id: 'synology', capabilities: { virtualMachine: false } } });
    await Vue.nextTick();
    assert.equal(platform.isSynology.value, true);
    requests[2].resolve({ data: { id: 'linux' } });
    requests[1].reject(new Error('late failure'));
    await Vue.nextTick();
    assert.equal(platform.isSynology.value, true);
    assert.equal(platform.supports('virtualMachine'), false);
});

test('returning to the same node does not let a stale retry enable legacy controls', async (t) => {
    const { currentNode, platform, requests } = mountPlatform(t);
    requests[0].reject(new Error('timeout'));
    await Vue.nextTick();
    platform.retryPlatform();
    const retry = requests.at(-1);
    currentNode.value = 'remote';
    currentNode.value = 'local';

    retry.reject({ response: { status: 404 } });
    await Vue.nextTick();
    assert.equal(platform.platformReady.value, false);
    assert.equal(platform.supports('dockerDaemonWrite'), false);

    requests.at(-1).resolve({ data: { id: 'synology' } });
    await Vue.nextTick();
    assert.equal(platform.isSynology.value, true);
    assert.equal(platform.supports('dockerDaemonWrite'), false);
});

test('an HTTP 404 for an older agent falls back to standard controls', async (t) => {
    const { platform, requests } = mountPlatform(t);
    requests[0].reject({ response: { status: 404 } });
    await Vue.nextTick();
    assert.equal(platform.platformReady.value, true);
    assert.equal(platform.platformFailed.value, false);
    assert.equal(platform.isSynology.value, false);
    assert.equal(platform.supports('dockerDaemonWrite'), true);
    assert.equal(platform.supports('virtualMachine'), true);
});

test('probe failures keep controls read-only without identifying the node as DSM until retry succeeds', async (t) => {
    const { platform, requests } = mountPlatform(t);
    for (const error of [
        new Error('timeout'),
        { response: { status: 403 } },
        { response: { status: 502 } },
        { code: 404, message: 'application error' },
    ]) {
        requests.at(-1).reject(error);
        await Vue.nextTick();
        assert.equal(platform.platformReady.value, true);
        assert.equal(platform.platformFailed.value, true);
        assert.equal(platform.isSynology.value, false);
        assert.equal(platform.supports('dockerDaemonWrite'), false);
        assert.equal(platform.supports('virtualMachine'), false);
        const count = requests.length;
        platform.retryPlatform();
        platform.retryPlatform();
        assert.equal(requests.length, count + 1);
        assert.equal(requests.at(-1).node, 'local');
        assert.equal(platform.platformReady.value, false);
        assert.equal(platform.platformFailed.value, false);
        assert.equal(platform.supports('virtualMachine'), false);
    }
    requests.at(-1).resolve({ data: { id: 'linux' } });
    await Vue.nextTick();
    assert.equal(platform.platformFailed.value, false);
    assert.equal(platform.supports('virtualMachine'), true);
});

test('invalid responses do not enable host operations and switching nodes clears the retry state', async (t) => {
    const { currentNode, platform, requests } = mountPlatform(t);
    for (const response of [undefined, { data: null }, { data: {} }, { data: { id: 'legacy' } }]) {
        requests.at(-1).resolve(response);
        await Vue.nextTick();
        assert.equal(platform.platformFailed.value, true);
        assert.equal(platform.isSynology.value, false);
        assert.equal(platform.supports('hostSettings'), false);
        currentNode.value = 'node-' + requests.length;
        assert.equal(platform.platformFailed.value, false);
    }
    requests.at(-1).resolve({ data: { id: 'synology' } });
    await Vue.nextTick();
    assert.equal(platform.isSynology.value, true);
    assert.equal(platform.supports('hostSettings'), false);
});
