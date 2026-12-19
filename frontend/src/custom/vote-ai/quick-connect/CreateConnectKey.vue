<template>
  <section class="space-y-4" data-testid="create-connect-key">
    <p v-if="loading" role="status" class="py-4 text-sm text-gray-500 dark:text-gray-400">{{ t('quickCreateKey.loading') }}</p>
    <div v-else-if="loadError" role="alert" class="space-y-3 rounded-xl border border-red-200 bg-red-50/60 p-4 text-sm text-red-700 dark:border-red-900/50 dark:bg-red-950/20 dark:text-red-300">
      <p>{{ t('quickCreateKey.loadError') }}</p>
      <button type="button" class="btn btn-secondary btn-sm" data-testid="create-key-reload" @click="loadGroups">{{ t('quickCreateKey.retry') }}</button>
    </div>
    <div v-else-if="!availableGroups.length" class="space-y-2 rounded-xl border border-gray-200 bg-gray-50 p-4 text-sm dark:border-dark-700 dark:bg-dark-900/40" data-testid="create-key-no-groups" role="status">
      <p class="font-medium text-gray-900 dark:text-white">{{ t(scene === 'image' ? 'quickCreateKey.noImageGroups' : 'quickCreateKey.noTextGroups') }}</p>
      <p class="leading-6 text-gray-500 dark:text-gray-400">{{ t('quickCreateKey.noGroupsHelp') }}</p>
      <slot name="empty-actions">
        <RouterLink to="/dashboard" class="inline-flex text-primary-600 hover:underline dark:text-primary-400">{{ t('quickCreateKey.account') }}</RouterLink>
      </slot>
    </div>
    <form v-else class="space-y-4" data-testid="create-key-form" @submit.prevent="createKey">
      <fieldset :disabled="creating || completed" class="space-y-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <legend class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('quickCreateKey.group') }}</legend>
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('quickCreateKey.freeCreateHint') }}</span>
        </div>

        <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          <label
            v-for="group in primaryGroups"
            :key="group.id"
            class="flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 transition-all"
            :class="selectedGroupId === group.id ? 'border-primary-500 bg-primary-50/70 ring-1 ring-primary-500/30 dark:border-primary-500 dark:bg-primary-950/30' : 'border-gray-200 bg-white hover:border-primary-300 dark:border-dark-600 dark:bg-dark-800'"
            :data-testid="`create-key-group-${group.id}`"
          >
            <input v-model="selectedGroupId" type="radio" name="connect-key-group" :value="group.id" class="mt-0.5 shrink-0 accent-primary-600" />
            <span class="min-w-0 flex-1">
              <span class="flex items-center justify-between gap-2">
                <span class="truncate text-sm font-semibold text-gray-900 dark:text-white">{{ group.name }}</span>
                <span v-if="groupRateBadge(group)" class="shrink-0 rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300">{{ groupRateBadge(group) }}</span>
              </span>
              <span v-if="group.description" class="mt-1 line-clamp-1 block text-xs text-gray-500 dark:text-gray-400" :title="group.description">{{ group.description }}</span>
              <span v-else class="mt-1 block text-xs text-gray-500 dark:text-gray-400">{{ t(group.subscription_type === 'subscription' ? 'quickCreateKey.subscriptionShort' : 'quickCreateKey.standardShort') }}</span>
              <span v-if="scene === 'text' && app && isCnOaiGroup(group) && supportsAutomaticConfig(group, app)" class="mt-1 block text-[11px] font-medium text-primary-700 dark:text-primary-300">{{ t('quickCreateKey.cnOai') }}</span>
              <span v-if="scene === 'image' && imagePrices(group).length" class="mt-1 block truncate text-[11px] text-gray-500 dark:text-gray-400">
                {{ imagePrices(group).map(p => `${p.size} $${p.price}`).join(' · ') }}
              </span>
            </span>
          </label>
        </div>

        <details v-if="manualOnlyGroups.length" class="rounded-xl border border-gray-200/80 bg-gray-50/60 px-3 py-2 text-xs dark:border-dark-700 dark:bg-dark-900/30" data-testid="create-key-manual-groups">
          <summary class="cursor-pointer font-medium text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200">
            {{ t('quickCreateKey.otherManualGroups', { count: manualOnlyGroups.length, app: appLabel }) }}
          </summary>
          <div class="mt-2.5 grid grid-cols-1 gap-2 sm:grid-cols-2">
            <label
              v-for="group in manualOnlyGroups"
              :key="group.id"
              class="flex cursor-pointer items-start gap-2.5 rounded-lg border p-2.5 transition-colors"
              :class="selectedGroupId === group.id ? 'border-primary-500 bg-primary-50/60 dark:bg-primary-950/30' : 'border-gray-200 bg-white dark:border-dark-600 dark:bg-dark-800'"
              :data-testid="`create-key-group-${group.id}`"
            >
              <input v-model="selectedGroupId" type="radio" name="connect-key-group" :value="group.id" class="mt-0.5 shrink-0 accent-primary-600" />
              <span class="min-w-0 flex-1">
                <span class="flex items-center justify-between gap-2">
                  <span class="truncate text-xs font-semibold text-gray-900 dark:text-white">{{ group.name }}</span>
                  <span v-if="groupRateBadge(group)" class="shrink-0 rounded-full bg-gray-100 px-1.5 py-0.5 text-[10px] font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">{{ groupRateBadge(group) }}</span>
                </span>
                <span v-if="group.description" class="mt-0.5 line-clamp-1 block text-[11px] text-gray-500 dark:text-gray-400">{{ group.description }}</span>
              </span>
            </label>
          </div>
        </details>

        <div>
          <button
            v-if="!showCustomName"
            type="button"
            class="text-xs font-medium text-gray-500 hover:text-primary-600 dark:text-gray-400 dark:hover:text-primary-300"
            @click="showCustomName = true"
          >
            {{ t('quickCreateKey.customizeName', { name: defaultName }) }}
          </button>
          <label v-else class="block text-xs text-gray-700 dark:text-gray-300">
            <span>{{ t('quickCreateKey.name') }}</span>
            <input v-model="name" type="text" maxlength="100" autocomplete="off" :placeholder="defaultName" class="input mt-1.5 h-9 w-full max-w-sm text-sm" data-testid="create-key-name" />
          </label>
        </div>
      </fieldset>

      <div v-if="createError" role="alert" class="space-y-2 rounded-lg border border-red-200 bg-red-50 p-3 text-xs text-red-700 dark:border-red-900/50 dark:bg-red-950/20 dark:text-red-300" data-testid="create-key-error">
        <p>{{ t(createError) }}</p>
        <button v-if="createError === 'quickCreateKey.groupDenied'" type="button" class="btn btn-secondary btn-sm" @click="loadGroups">{{ t('quickCreateKey.retry') }}</button>
        <button v-else type="button" class="btn btn-secondary btn-sm" data-testid="create-key-check-existing" @click="emit('refresh-keys')">{{ t('quickCreateKey.checkExisting') }}</button>
      </div>
      <p v-if="completed" role="status" class="text-sm text-emerald-700 dark:text-emerald-300">{{ t('quickCreateKey.created') }}</p>

      <div class="flex flex-wrap items-center justify-between gap-3 pt-1">
        <button v-if="showCancel" type="button" class="text-sm text-gray-500 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white" :disabled="creating" data-testid="create-key-cancel" @click="emit('cancel')">{{ t('quickCreateKey.cancel') }}</button>
        <button type="submit" class="btn btn-primary min-h-10 w-full justify-center px-5 sm:ml-auto sm:w-auto" :disabled="!selectedGroup || creating || completed" data-testid="create-key-submit">
          {{ t(creating ? 'quickCreateKey.creating' : 'quickCreateKey.create') }}
        </button>
      </div>
    </form>
  </section>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { keysAPI, userGroupsAPI } from '@/api'
import { useAuthStore } from '@/stores/auth'
import type { ApiKey, Group } from '@/types'
import { CC_SWITCH_APP_CATALOG, type CcSwitchAppType } from '@/utils/ccswitchImport'
import { isCnOaiGroup } from '@/utils/cnOaiSetup'
import { extractApiErrorCode } from '@/utils/apiError'
import { supportsAutomaticConfig } from './auto-config'

const props = withDefaults(defineProps<{ scene: 'text' | 'image'; app?: CcSwitchAppType; showCancel?: boolean }>(), { showCancel: false })
const emit = defineEmits<{ created: [key: ApiKey]; cancel: []; 'refresh-keys': []; busy: [value: boolean] }>()
const { t } = useI18n()
const auth = useAuthStore()
const groups = ref<Group[]>([])
const userGroupRates = ref<Record<number, number>>({})
const selectedGroupId = ref<number | null>(null)
const name = ref('')
const showCustomName = ref(false)
const loading = ref(true)
const loadError = ref(false)
const creating = ref(false)
watch(creating, value => emit('busy', value), { flush: 'sync' })
const completed = ref(false)
const createError = ref('')
let controller: AbortController | null = null
let readSequence = 0
let identitySequence = 0
let active = true

const availableGroups = computed(() => groups.value.filter(group =>
  (!group.status || group.status === 'active') && (props.scene === 'image'
    ? group.platform === 'openai' && group.image_only === true && group.allow_image_generation === true
    : !group.image_only),
))

const compatibleGroups = computed(() => {
  if (props.scene !== 'text' || !props.app) return availableGroups.value
  return availableGroups.value.filter(group => supportsAutomaticConfig(group, props.app!))
})

const primaryGroups = computed(() => compatibleGroups.value.length ? compatibleGroups.value : availableGroups.value)
const manualOnlyGroups = computed(() => {
  if (props.scene !== 'text' || !props.app || !compatibleGroups.value.length) return []
  return availableGroups.value.filter(group => !supportsAutomaticConfig(group, props.app!))
})

const selectedGroup = computed(() => availableGroups.value.find(group => group.id === selectedGroupId.value))
const appLabel = computed(() => CC_SWITCH_APP_CATALOG.find(app => app.id === props.app)?.label || t('quickCreateKey.defaultApp'))
const defaultName = computed(() => props.scene === 'image' ? t('quickCreateKey.defaultImageName') : t('quickCreateKey.defaultTextName', { app: appLabel.value }))

function groupRateBadge(group: Group): string {
  if (group.subscription_type === 'subscription') return t('quickCreateKey.subscriptionBadge')
  if (props.scene !== 'text') return ''
  const rate = userGroupRates.value[group.id] ?? group.rate_multiplier
  if (typeof rate === 'number' && Number.isFinite(rate)) return `${rate}x`
  return ''
}

function imagePrices(group: Group): Array<{ size: string; price: number }> {
  return [
    { size: '1K', price: group.image_price_1k },
    { size: '2K', price: group.image_price_2k },
    { size: '4K', price: group.image_price_4k },
  ].filter((entry): entry is { size: string; price: number } => typeof entry.price === 'number' && Number.isFinite(entry.price) && entry.price >= 0)
}

watch([primaryGroups, availableGroups], ([primary, available]) => {
  if (selectedGroupId.value !== null && primary.some(group => group.id === selectedGroupId.value)) return
  if (primary.length) {
    selectedGroupId.value = primary[0].id
    return
  }
  selectedGroupId.value = available[0]?.id ?? null
})

async function loadGroups(): Promise<void> {
  controller?.abort()
  const request = ++readSequence
  const identity = identitySequence
  const userId = auth.user?.id
  const requestController = new AbortController()
  controller = requestController
  groups.value = []
  userGroupRates.value = {}
  selectedGroupId.value = null
  loadError.value = false
  createError.value = ''
  loading.value = true
  if (userId == null) {
    loading.value = false
    return
  }
  try {
    const [available, rates] = await Promise.all([
      userGroupsAPI.getAvailable({ signal: requestController.signal }),
      userGroupsAPI.getUserGroupRates({ signal: requestController.signal }),
    ])
    if (!active || requestController.signal.aborted || request !== readSequence || identity !== identitySequence || userId !== auth.user?.id) return
    groups.value = available
    userGroupRates.value = rates
  } catch {
    if (active && !requestController.signal.aborted && request === readSequence && identity === identitySequence) loadError.value = true
  } finally {
    if (active && request === readSequence && identity === identitySequence) {
      loading.value = false
      controller = null
    }
  }
}

async function createKey(): Promise<void> {
  const group = selectedGroup.value
  const userId = auth.user?.id
  if (!active || userId == null || !group || loading.value || loadError.value || creating.value || completed.value) return
  const identity = identitySequence
  creating.value = true
  createError.value = ''
  try {
    const created = await keysAPI.create(name.value.trim() || defaultName.value, group.id)
    if (!active || identity !== identitySequence || userId !== auth.user?.id) return
    completed.value = true
    emit('created', { ...created, group: created.group ?? (created.group_id === group.id ? group : undefined) })
  } catch (error) {
    if (!active || identity !== identitySequence || userId !== auth.user?.id) return
    createError.value = extractApiErrorCode(error) === 'GROUP_NOT_ALLOWED' ? 'quickCreateKey.groupDenied' : 'quickCreateKey.createError'
  } finally {
    if (active && identity === identitySequence && userId === auth.user?.id) creating.value = false
  }
}

watch(() => auth.user?.id, () => {
  identitySequence++
  name.value = ''
  showCustomName.value = false
  creating.value = false
  completed.value = false
  void loadGroups()
}, { immediate: true, flush: 'sync' })

onUnmounted(() => {
  active = false
  identitySequence++
  controller?.abort()
  emit('busy', false)
})
</script>
