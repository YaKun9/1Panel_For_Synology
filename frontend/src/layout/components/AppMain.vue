<template>
    <div>
        <PlatformNotice />
        <RouterViewCache :keep-alive="keepAlive" with-transition />
    </div>
</template>

<script setup lang="ts">
import PlatformNotice from '@/components/platform-notice/index.vue';
import type { KeepAlivePattern } from '@/utils/tab-cache';

defineProps<{
    keepAlive?: KeepAlivePattern | null;
}>();
</script>
