<script setup lang="ts">
defineProps<{
  disabled?: boolean
}>()

const emit = defineEmits<{
  upload: [files: File[]]
}>()

const showPreferences = ref(false)
</script>

<template>
  <div class="min-w-0">
    <UploadPreferencesPanel
      v-if="showPreferences"
      @back="showPreferences = false"
    />
    <ImageUploader
      v-else
      :disabled="disabled"
      @upload="emit('upload', $event)"
      @open-settings="showPreferences = true"
    />
  </div>
</template>
