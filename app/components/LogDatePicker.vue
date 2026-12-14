<script setup lang="ts">
defineProps<{
  label: string
  disabled?: boolean
  min?: string
  max?: string
}>()
const model = defineModel<string>({ required: true })
</script>

<template>
  <AppDatePicker
    v-model="model"
    :label="label"
    :disabled="disabled"
    :min="min"
    :max="max"
  />
</template>
