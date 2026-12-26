<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  type Execution,
  showProjectExecution,
  purgeProjectExecution,
} from '../../../client'
import AnsiOutput from '@/components/ansi-output'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { toast } from '@/components/ui/toast'
import { useProjectsStore } from '@/feature/projects/store/projects'
import {
  isTerminalStatus,
  useExecutionStream,
} from '../composables/useExecutionStream'

const route = useRoute()
const router = useRouter()
const projectsStore = useProjectsStore()

const execution = ref<Execution | null>(null)
const isLoading = ref(false)
const output = ref<HTMLElement | null>(null)
const stream = useExecutionStream()

// The streamed status is newer than the loaded record once it arrived.
const status = computed(() => stream.status.value || execution.value?.status)
const isPurgeOpen = ref(false)
const isPurging = ref(false)

function formatDate(value?: string) {
  if (!value) {
    return ''
  }

  return new Intl.DateTimeFormat('en-US').format(new Date(value))
}

function projectId(): string | undefined {
  return projectsStore.selectedProject?.id
}

async function loadExecution() {
  const pid = projectId()

  if (!pid) {
    return
  }

  isLoading.value = true

  const { data, error } = await showProjectExecution({
    path: {
      project_id: pid,
      execution_id: String(route.params.execution_id),
    },
  })

  isLoading.value = false

  if (error) {
    throw error
  }

  execution.value = data
}

async function performPurge() {
  const pid = projectId()

  if (!pid || !execution.value?.id) {
    return
  }

  isPurging.value = true

  try {
    const { error } = await purgeProjectExecution({
      path: { project_id: pid, execution_id: execution.value.id },
    })

    if (error) {
      console.error(error)

      toast({
        title: 'An error occurred',
        description:
          'We have encountered an unexpected issue while purging the execution. Try again later.',
        variant: 'destructive',
      })

      return
    }

    toast({
      title: 'Success',
      description: 'Execution successfully purged.',
    })
  } catch (error) {
    console.error(error)

    toast({
      title: 'An error occurred',
      description:
        'We have encountered an unexpected issue while purging the execution. Try again later.',
      variant: 'destructive',
    })
  } finally {
    isPurging.value = false
    isPurgeOpen.value = false
  }
}

function followExecution() {
  const pid = projectId()

  if (pid) {
    stream.start(pid, String(route.params.execution_id))
  }
}

// Reload the record once the run is over, to pick up everything the stream
// does not carry, e.g. the final update time.
watch(
  () => stream.status.value,
  (value) => {
    if (isTerminalStatus(value)) {
      loadExecution()
    }
  }
)

// Keep the end of the log in view while it grows.
watch(
  () => stream.output.value,
  async () => {
    await nextTick()

    output.value?.scrollIntoView?.({ block: 'end' })
  }
)

onMounted(() => {
  loadExecution()
  followExecution()
})
</script>

<template>
  <div class="flex flex-col gap-4">
    <Button
      variant="outline"
      class="w-fit"
      @click="router.push({ name: 'executions' })"
    >
      Back to executions
    </Button>

    <template v-if="execution">
      <Card>
        <CardHeader>
          <CardTitle>{{ execution.name || execution.id }}</CardTitle>
        </CardHeader>
        <CardContent class="grid gap-2">
          <div><span class="font-medium">Status:</span> {{ status }}</div>
          <div>
            <span class="font-medium">Template:</span>
            {{ execution.template?.name }}
          </div>
          <div>
            <span class="font-medium">Debug:</span>
            {{ execution.debug ? 'Yes' : 'No' }}
          </div>
          <div>
            <span class="font-medium">Branch:</span> {{ execution.branch }}
          </div>
          <div>
            <span class="font-medium">Limit:</span> {{ execution.limit }}
          </div>
          <div>
            <span class="font-medium">Created:</span>
            {{ formatDate(execution.created_at) }}
          </div>
          <div>
            <span class="font-medium">Updated:</span>
            {{ formatDate(execution.updated_at) }}
          </div>

          <Button
            variant="destructive"
            class="w-fit"
            @click="isPurgeOpen = true"
          >
            Purge
          </Button>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Output</CardTitle>
        </CardHeader>
        <CardContent>
          <p v-if="stream.isConnecting.value">Loading...</p>
          <pre
            v-else
            ref="output"
            class="whitespace-pre-wrap rounded-md bg-muted p-4 text-sm"
          ><AnsiOutput v-if="stream.output.value" :text="stream.output.value" /><template v-else>No output yet.</template></pre>
          <p
            v-if="stream.hasFailed.value"
            class="mt-2 text-sm text-muted-foreground"
          >
            Live updates are unavailable, reload the page to try again.
          </p>
        </CardContent>
      </Card>
    </template>

    <p v-else-if="isLoading">Loading...</p>

    <Dialog v-model:open="isPurgeOpen">
      <DialogContent class="max-w-sm">
        <DialogHeader>
          <DialogTitle>Purge execution</DialogTitle>
          <DialogDescription>
            Are you sure you want to purge this execution's output? This action
            cannot be undone.
          </DialogDescription>
        </DialogHeader>

        <DialogFooter>
          <Button
            variant="secondary"
            :disabled="isPurging"
            @click="isPurgeOpen = false"
            >Cancel</Button
          >
          <Button
            variant="destructive"
            :disabled="isPurging"
            @click="performPurge"
            >Purge</Button
          >
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
