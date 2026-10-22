<template>
    <el-alert
        v-if="restricted"
        type="info"
        :closable="false"
        show-icon
        class="mb-4"
        :title="$t('synology.managedHost')"
    />
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { useGlobalStore } from '@/composables/useGlobalStore';
import http from '@/api';

const { currentNode } = useGlobalStore();
const route = useRoute();
const synology = ref(false);
const restricted = computed(
    () => synology.value && /^\/(hosts\/(firewall|ssh|disk)|toolbox|containers\/setting|settings)/.test(route.path),
);
let generation = 0;
watch(
    currentNode,
    async (node) => {
        const request = ++generation;
        synology.value = false;
        try {
            const result = await http.get<{ id: string }>(
                '/hosts/platform',
                {},
                { headers: { CurrentNode: node }, skipErrorMessage: true },
            );
            if (request === generation) synology.value = result.data.id === 'synology';
        } catch {
            // Older agents do not expose platform capabilities. Backend guards
            // remain authoritative on agents that support the DSM profile.
        }
    },
    { immediate: true },
);
</script>
