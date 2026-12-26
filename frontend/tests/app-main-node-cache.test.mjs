import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { compileScript, parse } from '@vue/compiler-sfc';
import ts from 'typescript';
import * as Vue from 'vue';

const source = readFileSync(new URL('../src/layout/components/AppMain.vue', import.meta.url), 'utf8');
const { descriptor } = parse(source, { filename: 'AppMain.vue' });
const script = compileScript(descriptor, { id: 'app-main', inlineTemplate: true });
const { outputText } = ts.transpileModule(script.content, {
    compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.CommonJS },
});

test('AppMain keeps the cache on the same node and discards it when switching nodes', async (t) => {
    const currentNode = Vue.ref('local');
    const route = Vue.reactive({ path: '/containers/setting', meta: {} });
    const modules = {
        vue: Vue,
        'vue-router': { useRoute: () => route },
        '@/composables/useGlobalStore': { useGlobalStore: () => ({ currentNode }) },
        '@/composables/usePlatform': { usePlatform: () => ({ supports: () => currentNode.value === 'local' }) },
        '@/components/platform-notice/index.vue': { __esModule: true, default: () => null },
    };
    const component = {};
    new Function('require', 'exports', outputText)((name) => modules[name], component);
    const renderer = Vue.createRenderer({
        createElement: () => ({}),
        createComment: () => ({}),
        parentNode: () => ({}),
        nextSibling: () => null,
        insert() {},
        remove() {},
    });
    const app = renderer.createApp(component.default, { keepAlive: ['ContainerSetting'] });
    const disposed = [];
    const mounts = [];
    app.component('RouterViewCache', {
        props: { showRoute: Boolean },
        setup(props) {
            const node = currentNode.value;
            mounts.push({ node, visible: props.showRoute });
            Vue.onUnmounted(() => disposed.push(node));
            return () => null;
        },
    });
    app.mount({});
    t.after(() => app.unmount());

    route.path = '/hosts/firewall/rules';
    await Vue.nextTick();
    assert.deepEqual(mounts, [{ node: 'local', visible: true }]);
    assert.deepEqual(disposed, []);

    currentNode.value = 'nas';
    await Vue.nextTick();
    assert.deepEqual(mounts[1], { node: 'nas', visible: false });
    assert.deepEqual(disposed, ['local']);

    currentNode.value = 'local';
    await Vue.nextTick();
    assert.deepEqual(mounts[2], { node: 'local', visible: true });
    assert.deepEqual(disposed, ['local', 'nas']);
});
