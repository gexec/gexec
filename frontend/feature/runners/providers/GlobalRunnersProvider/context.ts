import type { Runner } from '../../../../client'
import { createContext } from 'radix-vue'
import type { Ref } from 'vue'

export const [useGlobalRunners, provideGlobalRunnersContext] = createContext<{
  runners: Ref<Runner[]>
  isLoading: Ref<boolean>
  loadRunners: () => Promise<void>
  addRunner: (runner: Runner) => void
  updateRunner: (runner: Runner) => void
  removeRunner: (id: string) => void
}>('global-runners')
