import { computed, inject, provide, ref, shallowRef, watch, type InjectionKey } from 'vue';
import type { AxiosError } from 'axios';
import http from '@/api';
import { useGlobalStore } from '@/composables/useGlobalStore';

interface PlatformInfo {
    id: string;
    capabilities?: Record<string, boolean>;
}

const platformKey: InjectionKey<ReturnType<typeof createPlatform>> = Symbol('platform');

function createPlatform() {
    const { currentNode } = useGlobalStore();
    // undefined while probing, null when the probe failed.
    const info = shallowRef<PlatformInfo | null>();
    const attempt = ref(0);
    const platformReady = computed(() => info.value !== undefined);
    const platformFailed = computed(() => info.value === null);
    const isSynology = computed(() => info.value?.id === 'synology');
    const supports = (name: string) => !!info.value && (info.value.capabilities?.[name] ?? !isSynology.value);
    const retryPlatform = () => {
        if (platformFailed.value) attempt.value++;
    };

    watch(
        [currentNode, attempt],
        async ([node], _, onCleanup) => {
            const controller = new AbortController();
            onCleanup(() => controller.abort());
            info.value = undefined;
            try {
                const result = await http.get<PlatformInfo>(
                    '/hosts/platform',
                    {},
                    { headers: { CurrentNode: node }, signal: controller.signal, errorMessageMode: 'manual' },
                );
                if (controller.signal.aborted) return;
                const data = result?.data;
                info.value = data?.id === 'linux' || data?.id === 'synology' ? data : null;
            } catch (error) {
                if (controller.signal.aborted) return;
                // Only a missing HTTP endpoint identifies an older agent.
                info.value = (error as AxiosError)?.response?.status === 404 ? { id: 'legacy' } : null;
            }
        },
        { immediate: true, flush: 'sync' },
    );

    return { isSynology, platformReady, platformFailed, supports, retryPlatform };
}

export const providePlatform = () => provide(platformKey, createPlatform());
export const usePlatform = () => inject(platformKey)!;
