<script setup lang="ts">
// The confirmation dialog.
//
// The browser confirm box was the wrong tool here: it shows the address of
// the web view, which looks like a web page rather than an application.
import { onMounted, onUnmounted, ref } from "vue";

withDefaults(
  defineProps<{
    title: string;
    message: string;
    confirmLabel?: string;
    danger?: boolean;
  }>(),
  { confirmLabel: "Confirm", danger: false },
);

const emit = defineEmits<{
  (e: "confirm"): void;
  (e: "cancel"): void;
}>();

const cancelButton = ref<HTMLButtonElement | null>(null);

function onKey(event: KeyboardEvent) {
  if (event.key === "Escape") {
    event.preventDefault();
    emit("cancel");
  }
}

onMounted(() => {
  document.addEventListener("keydown", onKey);
  // The safe choice takes the focus, so a stray Enter cannot destroy
  // anything by accident.
  cancelButton.value?.focus();
});

onUnmounted(() => {
  document.removeEventListener("keydown", onKey);
});
</script>

<template>
  <div class="overlay" @click.self="emit('cancel')">
    <div
      class="dialog"
      role="alertdialog"
      aria-modal="true"
      :aria-label="title"
      @click.stop
    >
      <h2>{{ title }}</h2>
      <p class="message">{{ message }}</p>

      <footer>
        <button ref="cancelButton" @click="emit('cancel')">Cancel</button>
        <button
          class="primary"
          :class="{ danger }"
          @click="emit('confirm')"
        >
          {{ confirmLabel }}
        </button>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.35);
  display: grid;
  place-items: center;
  padding: 24px;
  z-index: 30;
}

.dialog {
  width: 100%;
  max-width: 360px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 14px;
  padding: 18px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.22);
}

h2 {
  font-size: 15px;
  font-weight: 600;
  margin: 0;
}

.message {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--text-muted);
  overflow-wrap: anywhere;
}

footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 2px;
}

button.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
  font-weight: 500;
}

button.primary:hover:not(:disabled) {
  color: #fff;
  filter: brightness(1.08);
}

button.primary.danger {
  background: var(--danger);
  border-color: var(--danger);
}

button.primary.danger:hover:not(:disabled) {
  filter: brightness(1.08);
}
</style>
