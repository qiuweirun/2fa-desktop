<script setup lang="ts">
// The gate in front of the vault: it asks for the master password, or
// offers to unlock with the cached token.
import { ref } from "vue";
import { vault } from "../api";

const emit = defineEmits<{ (e: "unlocked"): void }>();

const password = ref("");
const error = ref("");
const busy = ref(false);
const mode = ref<"password" | "token">("password");

async function submit() {
  if (busy.value) return;
  error.value = "";
  busy.value = true;
  try {
    await vault.unlock(password.value);
    password.value = "";
    emit("unlocked");
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}

async function useToken() {
  if (busy.value) return;
  error.value = "";
  busy.value = true;
  try {
    await vault.unlockWithToken();
    emit("unlocked");
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div class="unlock">
    <div class="badge" aria-hidden="true">
      <svg viewBox="0 0 24 24" width="28" height="28" fill="none" stroke="currentColor" stroke-width="1.8">
        <rect x="4.5" y="10" width="15" height="10.5" rx="2.5" />
        <path d="M8 10V7a4 4 0 0 1 8 0v3" />
      </svg>
    </div>

    <h1>2fa-desktop</h1>
    <p class="hint">
      {{
        mode === "password"
          ? "Enter your master password to unlock the vault."
          : "Unlock with the token cached in your system keyring."
      }}
    </p>

    <form v-if="mode === 'password'" @submit.prevent="submit">
      <input
        v-model="password"
        type="password"
        placeholder="Master password"
        autocomplete="current-password"
        autofocus
      />
      <button type="submit" class="primary" :disabled="busy || !password">
        {{ busy ? "Unlocking…" : "Unlock" }}
      </button>
    </form>

    <div v-else class="token-row">
      <button class="primary" :disabled="busy" @click="useToken">
        {{ busy ? "Unlocking…" : "Unlock with token" }}
      </button>
      <button :disabled="busy" @click="mode = 'password'">Use password</button>
    </div>

    <p v-if="error" class="error" role="alert">{{ error }}</p>

    <button
      v-if="mode === 'password'"
      class="link"
      :disabled="busy"
      @click="mode = 'token'"
    >
      Use the cached token instead
    </button>
  </div>
</template>

<style scoped>
.unlock {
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

.token-row {
  display: flex;
  flex-direction: column;
  gap: 8px;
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

button.link {
  border: none;
  background: none;
  color: var(--text-muted);
  font-size: 13px;
  text-decoration: underline;
  padding: 4px;
}

button.link:hover:not(:disabled) {
  color: var(--accent);
}

.error {
  margin: 0;
  color: var(--danger);
  font-size: 13px;
  max-width: 320px;
}
</style>
