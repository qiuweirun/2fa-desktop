<script setup lang="ts">
// The first-run screen: it creates the vault and asks for a master
// password. It replaces the unlock screen until a vault exists.
import { computed, ref } from "vue";
import { vault } from "../api";

const emit = defineEmits<{ (e: "created"): void }>();

const password = ref("");
const confirm = ref("");
const error = ref("");
const busy = ref(false);

const tooShort = computed(() => password.value.length < 8);
const mismatch = computed(
  () => confirm.value.length > 0 && confirm.value !== password.value,
);

async function submit() {
  if (busy.value) return;
  error.value = "";
  if (tooShort.value) {
    error.value = "The master password must be at least 8 characters.";
    return;
  }
  if (password.value !== confirm.value) {
    error.value = "The two passwords do not match.";
    return;
  }
  busy.value = true;
  try {
    await vault.setup(password.value);
    password.value = "";
    confirm.value = "";
    emit("created");
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div class="setup">
    <div class="badge" aria-hidden="true">
      <svg viewBox="0 0 24 24" width="28" height="28" fill="none" stroke="currentColor" stroke-width="1.8">
        <rect x="4.5" y="10" width="15" height="10.5" rx="2.5" />
        <path d="M8 10V7a4 4 0 0 1 8 0v3" />
      </svg>
    </div>

    <h1>Create your vault</h1>
    <p class="hint">
      This password encrypts every secret. It cannot be recovered, so keep it
      somewhere safe.
    </p>

    <form @submit.prevent="submit">
      <input
        v-model="password"
        type="password"
        placeholder="Master password (at least 8 characters)"
        autocomplete="new-password"
        autofocus
      />
      <input
        v-model="confirm"
        type="password"
        placeholder="Repeat the password"
        autocomplete="new-password"
      />
      <p v-if="mismatch" class="warn">The two passwords do not match.</p>
      <button
        type="submit"
        class="primary"
        :disabled="busy || tooShort || mismatch"
      >
        {{ busy ? "Creating…" : "Create vault" }}
      </button>
    </form>

    <p v-if="error" class="error" role="alert">{{ error }}</p>
  </div>
</template>

<style scoped>
.setup {
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 32px;
  text-align: center;
}

.badge {
  width: 56px;
  height: 56px;
  border-radius: 16px;
  display: grid;
  place-items: center;
  color: var(--accent);
  background: var(--accent-soft);
}

h1 {
  font-size: 17px;
  font-weight: 500;
  margin: 0;
}

.hint {
  margin: 0;
  color: var(--text-muted);
  font-size: 13px;
  max-width: 320px;
}

form {
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: 100%;
  max-width: 320px;
  margin-top: 4px;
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

.warn {
  margin: 0;
  color: var(--warn);
  font-size: 12px;
}

.error {
  margin: 0;
  color: var(--danger);
  font-size: 13px;
  max-width: 320px;
}
</style>
