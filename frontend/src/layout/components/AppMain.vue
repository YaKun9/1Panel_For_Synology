<template>
    <div>
        <PlatformNotice />
        <RouterViewCache
            :key="currentNode"
            :show-route="!route.path.startsWith('/hosts/firewall/') || supports('hostFirewall')"
            :keep-alive="keepAlive"
            :with-transition="route.meta.disableViewTransition !== true"
        />
    </div>
</template>

<script setup lang="ts">
import PlatformNotice from '@/components/platform-notice/index.vue';
import { useGlobalStore } from '@/composables/useGlobalStore';
import { usePlatform } from '@/composables/usePlatform';
import { useRoute } from 'vue-router';
import type { KeepAlivePattern } from '@/utils/tab-cache';

defineProps<{
    keepAlive?: KeepAlivePattern | null;
}>();

const route = useRoute();
const { currentNode } = useGlobalStore();
const { supports } = usePlatform();
</script>
