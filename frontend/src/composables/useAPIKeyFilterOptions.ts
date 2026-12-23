import { computed, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Group } from '@/types'

export function useAPIKeyFilterOptions(groups: Ref<Group[]>) {
  const { t } = useI18n()
  const groupFilterOptions = computed(() => [
    { value: '', label: t('keys.allGroups'), isMaintenance: false },
    { value: 0, label: t('keys.noGroup'), isMaintenance: false },
    ...groups.value.map(group => ({
      value: group.id, label: group.name, isMaintenance: group.is_maintenance
    }))
  ])
  const statusFilterOptions = computed(() => [
    { value: '', label: t('keys.allStatus') },
    { value: 'active', label: t('keys.status.active') },
    { value: 'inactive', label: t('keys.status.inactive') },
    { value: 'quota_exhausted', label: t('keys.status.quota_exhausted') },
    { value: 'expired', label: t('keys.status.expired') }
  ])
  return { groupFilterOptions, statusFilterOptions }
}
