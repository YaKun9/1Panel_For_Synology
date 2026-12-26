<template>
    <el-alert v-if="platformFailed" type="warning" :closable="false" show-icon class="mb-4">
        <template #title>
            {{ $t('synology.probeFailed') }}
            <el-button link type="primary" @click="retryPlatform">{{ $t('commons.button.retry') }}</el-button>
        </template>
    </el-alert>
    <el-alert
        v-else-if="restricted"
        type="info"
        :closable="false"
        show-icon
        class="mb-4"
        :title="$t('synology.managedHost')"
    />
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { usePlatform } from '@/composables/usePlatform';

const { isSynology, platformFailed, retryPlatform } = usePlatform();
const route = useRoute();
const restricted = computed(
    () =>
        isSynology.value &&
        /^\/(hosts\/(firewall|ssh|disk|network)|toolbox\/(device|fail2ban)|containers\/setting|settings)(\/|$)/.test(
            route.path,
        ),
);
</script>
