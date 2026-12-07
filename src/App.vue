<template>
  <div class="app">
    <!-- Top bar -->
    <div class="topbar">
      <div class="status-row">
        <span v-if="githubOk === true" class="dot ok" title="连通正常"></span>
        <span v-else-if="githubOk === false" class="dot fail" title="连接失败"></span>
        <span v-else class="dot"></span>
        <span v-if="status.latest" class="ver">{{ status.latest }}</span>
        <template v-if="status.latest && status.local">
          <span class="arrow">/</span>
          <span class="ver local">{{ status.local }}</span>
        </template>
        <span v-else-if="status.latest && !status.installed" class="ver missing">未安装</span>
        <span v-else-if="status.latest && !status.local" class="ver missing">本地版本未知</span>
        <span v-else-if="status.local" class="ver local">{{ status.local }}</span>
        <span v-else-if="checking" class="ver dim">检测中...</span>
        <button class="icon-btn" @click="refreshVersion" :disabled="checking || busy" title="刷新">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><path d="M23 4v6h-6"/><path d="M1 20v-6h6"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10"/><path d="M20.49 15a9 9 0 0 1-14.85 3.36L1 14"/></svg>
        </button>
      </div>
      <button class="icon-btn gear" @click="openSettings" :disabled="busy" title="设置">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>
      </button>
    </div>

    <!-- Main -->
    <div class="main">
      <div class="left">
        <div class="btn-group">
          <button class="btn primary" @click="launchAll" :disabled="busy || checking">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor"><path d="M8 5v14l11-7z"/></svg>
            启动游戏 / WeGame
          </button>
          <button class="btn" @click="launchRocomOnly" :disabled="busy">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor"><polygon points="5,3 19,12 5,21"/></svg>
            仅启动 Helper
          </button>
          <button class="btn" @click="openHelperPanel" :disabled="openingPanel">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18"/></svg>
            {{ openingPanel ? "正在连接面板…" : "打开 Helper 面板" }}
          </button>
          <transition name="fade">
            <button v-if="needUpdate" class="btn accent" @click="doUpdate" :disabled="busy">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7,10 12,15 17,10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
              更新到 {{ status.latest }}
            </button>
          </transition>
          <button class="btn" @click="redownload" :disabled="busy">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M23 4v6h-6"/><path d="M1 20v-6h6"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10"/><path d="M20.49 15a9 9 0 0 1-14.85 3.36L1 14"/></svg>
            重新下载
          </button>
          <div class="busy" v-if="busy">
            <div class="spin"></div>
            <span>{{ busyText }} {{ progress }}</span>
          </div>
        </div>

        <!-- Release info from Atom Feed -->
        <div class="release-card" v-if="status.notes">
          <div class="release-head">
            <span class="release-title">更新日志</span>
            <span class="release-date" v-if="status.updated">{{ formatDate(status.updated) }}</span>
          </div>
          <div class="release-notes" v-html="releaseNotes" @click="openReleaseLink"></div>
        </div>
      </div>

      <div class="right">
        <div class="log-head">
          <span>日志</span>
          <button v-if="logs.length" class="log-clear" @click="logs = []">清空</button>
        </div>
        <div class="log-box" ref="logBox">
          <div v-for="(l, i) in logs" :key="i" :class="'log-line ' + l.level">
            <span class="log-time">{{ l.time }}</span>
            <span class="log-msg">{{ l.msg }}</span>
          </div>
          <div v-if="!logs.length" class="log-empty">等待操作</div>
        </div>
      </div>
    </div>

    <!-- Settings -->
    <transition name="modal">
      <div class="overlay" v-if="showSettings" @click.self="showSettings = false">
        <div class="modal">
          <div class="modal-head">
            <span>设置</span>
            <button class="close" @click="showSettings = false">&times;</button>
          </div>
          <div class="modal-body">
            <label class="field">
              <span class="label">游戏路径</span>
              <div class="row">
                <input v-model="draft.game_path" placeholder="留空则跳过" />
                <button @click="browse('game_path')">...</button>
              </div>
            </label>
            <label class="field">
              <span class="label">WeGame 路径</span>
              <div class="row">
                <input v-model="draft.wegame_path" placeholder="留空则跳过" />
                <button @click="browse('wegame_path')">...</button>
              </div>
            </label>
            <label class="field">
              <span class="label">存放父目录（自动创建 RocomHelper 子目录）</span>
              <div class="row">
                <input v-model="draft.store_path" />
                <button @click="browse('store_path')">...</button>
              </div>
            </label>
            <label class="toggle-row">
              <span class="label">启动前询问更新</span>
              <button class="toggle" :class="{ on: draft.ask_before_update }" @click="draft.ask_before_update = !draft.ask_before_update">
                <span class="knob"></span>
              </button>
            </label>
          </div>
          <div class="modal-foot">
            <button class="save" @click="saveSettings" :disabled="saving">保存</button>
          </div>
        </div>
      </div>
    </transition>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, onUnmounted, nextTick } from "vue";
import DOMPurify from "dompurify";
import { Launcher, events } from "./mygo";

const checking = ref(true);
const busy = ref(false);
const openingPanel = ref(false);
const busyText = ref("");
const progress = ref("");
const showSettings = ref(false);
const saving = ref(false);
const logBox = ref(null);
const logs = ref([]);
const githubOk = ref(null);
let versionRequest = 0;

const status = reactive({ latest: "", local: "", updated: "", notes: "", installed: false });
const settings = reactive({ game_path: "", wegame_path: "", store_path: "", ask_before_update: true });
const draft = reactive({ ...settings });

const needUpdate = computed(() => status.latest && status.latest !== status.local);
const releaseNotes = computed(() => DOMPurify.sanitize(status.notes, {
  ALLOWED_TAGS: ["a", "b", "blockquote", "br", "code", "del", "em", "h1", "h2", "h3", "h4", "h5", "h6", "hr", "i", "li", "ol", "p", "pre", "span", "strong", "ul"],
  ALLOWED_ATTR: ["href", "title"],
}));

async function openReleaseLink(event) {
  const link = event.target.closest("a[href]");
  if (!link) return;
  event.preventDefault();
  try {
    const address = new URL(link.getAttribute("href"), "https://github.com/h3110w0r1d-y/rocom-helper/releases/");
    await Launcher.openReleaseLink(address.href);
  } catch (error) {
    addLog("error", `打开链接失败: ${error.message}`);
  }
}

function formatDate(iso) {
  if (!iso) return "";
  return iso.substring(0, 10);
}

function addLog(level, msg) {
  const now = new Date();
  const time = `${String(now.getHours()).padStart(2, "0")}:${String(now.getMinutes()).padStart(2, "0")}:${String(now.getSeconds()).padStart(2, "0")}`;
  logs.value.push({ level, msg, time });
  nextTick(() => { if (logBox.value) logBox.value.scrollTop = logBox.value.scrollHeight; });
}

async function checkVersion() {
  const request = ++versionRequest;
  checking.value = true;
  try {
    const res = await Launcher.checkVersion();
    if (request !== versionRequest) return;
    Object.assign(status, res);
    githubOk.value = res.github_ok;
    if (res.local) addLog("info", `本地: ${res.local}`);
    if (res.latest) addLog("info", `最新: ${res.latest}`);
    if (res.latest && !res.installed) addLog("warning", "未安装，需要下载");
    else if (res.latest && res.latest !== res.local) addLog("warning", `有新版本: ${res.latest}`);
    else if (res.latest && res.latest === res.local) addLog("success", "已是最新");
  } catch (e) {
    if (request === versionRequest) addLog("error", `检测失败: ${e}`);
  } finally {
    if (request === versionRequest) checking.value = false;
  }
}

async function refreshVersion() {
  if (checking.value || busy.value) return;
  addLog("info", "重新检测...");
  await checkVersion();
}

async function loadSettings() {
  try { Object.assign(settings, await Launcher.getSettings()); }
  catch (e) { addLog("error", `加载设置失败: ${e}`); }
}

function openSettings() {
  Object.assign(draft, settings);
  showSettings.value = true;
}

async function saveSettings() {
  saving.value = true;
  try {
    const previousPath = settings.store_path;
    Object.assign(settings, await Launcher.saveSettings({ ...draft }));
    addLog("success", "设置已保存");
    showSettings.value = false;
    if (settings.store_path !== previousPath) await checkVersion();
  } catch (e) {
    addLog("error", `保存失败: ${e}`);
  } finally {
    saving.value = false;
  }
}

async function browse(field) {
  try {
    const selected = await Launcher.browsePath(field === "store_path");
    if (selected) draft[field] = selected;
  } catch (e) { addLog("error", `选择失败: ${e}`); }
}

async function launchRocomOnly() {
  if (busy.value) return;
  busy.value = true; busyText.value = "启动中...";
  addLog("info", "启动 Rocom Helper...");
  try { await Launcher.launchRocom(); addLog("success", "已启动"); }
  catch (e) { addLog("error", `失败: ${e}`); }
  finally { busy.value = false; }
}

async function openHelperPanel() {
  openingPanel.value = true;
  try {
    await Launcher.openHelperPanel();
  } catch (error) {
    addLog("error", error.message);
  } finally {
    openingPanel.value = false;
  }
}

async function launchAll() {
  if (busy.value) return;
  if (needUpdate.value && settings.ask_before_update) { addLog("warning", "有新版本，请先更新"); return; }
  busy.value = true;
  try {
    if (!status.installed && status.latest) {
      addLog("warning", "未安装，正在下载...");
      busyText.value = "下载中...";
      await downloadAndRefresh();
    }
    busyText.value = "启动中...";
    addLog("info", "启动 Rocom Helper...");
    await Launcher.launchRocom(); addLog("success", "Helper 已启动");
    if (settings.game_path) { addLog("info", "启动游戏..."); await Launcher.launchGame("game"); addLog("success", "游戏已启动"); }
    if (settings.wegame_path) { addLog("info", "启动 WeGame..."); await Launcher.launchGame("wegame"); addLog("success", "WeGame 已启动"); }
  } catch (e) { addLog("error", `失败: ${e}`); }
  finally { busy.value = false; }
}

async function doUpdate() {
  if (busy.value) return;
  busy.value = true; busyText.value = "更新中...";
  addLog("info", "开始更新...");
  try { await downloadAndRefresh(); addLog("success", "更新完成"); }
  catch (e) { addLog("error", `更新失败: ${e}`); }
  finally { busy.value = false; }
}

async function downloadAndRefresh() {
  try {
    await Launcher.downloadHelper();
    await checkVersion();
  } finally {
    progress.value = "";
  }
}

async function redownload() {
  if (busy.value) return;
  busy.value = true; busyText.value = "等待确认...";
  try {
    if (!(await Launcher.confirmRedownload())) {
      addLog("info", "已取消");
      return;
    }
    busyText.value = "下载中...";
    await downloadAndRefresh();
  }
  catch (e) { addLog("error", `下载失败: ${e}`); }
  finally { busy.value = false; }
}

const removeListeners = [];
onMounted(async () => {
  removeListeners.push(
    events.backendLog.on(({ level, msg }) => addLog(level, msg)),
    events.downloadProgress.on(({ downloaded, total }) => {
      progress.value = total > 0 ? `${Math.min(100, Math.floor(100 * downloaded / total))}%` : "";
    }),
  );
  await loadSettings();
  addLog("info", "应用已启动");
  await checkVersion();
});
onUnmounted(() => removeListeners.forEach((remove) => remove()));
</script>

<style scoped>
.app {
  display: flex;
  flex-direction: column;
  height: 100vh;
  background: var(--bg);
  padding: 8px 10px;
  gap: 8px;
}

/* Top bar */
.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 24px;
  flex-shrink: 0;
}
.status-row {
  display: flex;
  align-items: center;
  gap: 5px;
}
.dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--border);
  flex-shrink: 0;
}
.dot.ok { background: #1a1a1a; }
.dot.fail { background: var(--text-faint); }
.ver {
  font-size: 12px;
  color: var(--text);
  font-weight: 600;
}
.ver.local { color: var(--text-dim); font-weight: 400; }
.ver.missing { color: var(--text-faint); font-style: italic; }
.ver.dim { color: var(--text-faint); }
.arrow { color: var(--text-faint); font-size: 11px; }
.icon-btn {
  background: transparent;
  border: none;
  color: var(--text-dim);
  cursor: pointer;
  padding: 3px;
  border-radius: 4px;
  display: flex;
  align-items: center;
  transition: all 0.15s;
}
.icon-btn:hover:not(:disabled) {
  color: var(--text);
  background: var(--surface-hover);
}
.icon-btn:disabled { opacity: 0.3; cursor: not-allowed; }
.gear { margin-left: 4px; }

/* Main */
.main {
  flex: 1;
  display: flex;
  gap: 8px;
  min-height: 0;
}

/* Left panel */
.left {
  flex: 0 0 200px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
}
.btn-group {
  display: flex;
  flex-direction: column;
  gap: 5px;
  flex-shrink: 0;
}
.btn {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 12px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  color: var(--text);
  cursor: pointer;
  font-size: 12px;
  transition: all 0.15s;
  font-family: inherit;
}
.btn:hover:not(:disabled) {
  background: var(--surface-hover);
  border-color: var(--text-faint);
}
.btn:disabled { opacity: 0.3; cursor: not-allowed; }
.btn.primary {
  background: var(--accent);
  color: #fff;
  border-color: var(--accent);
  font-weight: 600;
}
.btn.primary:hover:not(:disabled) {
  background: #333;
}
.btn.accent {
  border-color: var(--accent);
  color: var(--accent);
  font-weight: 600;
}
.btn.accent:hover:not(:disabled) {
  background: var(--accent);
  color: #fff;
}

.busy {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--text-dim);
  font-size: 11px;
  padding: 2px 0;
}
.spin {
  width: 12px;
  height: 12px;
  border: 2px solid var(--border);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
}
@keyframes spin { to { transform: rotate(360deg); } }

/* Release info card */
.release-card {
  flex: 1;
  overflow-y: auto;
  background: var(--surface);
  border: 1px solid var(--border-light);
  border-radius: var(--radius);
  padding: 8px 10px;
  min-height: 0;
}
.release-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}
.release-title {
  font-size: 11px;
  font-weight: 600;
  color: var(--text-dim);
  text-transform: uppercase;
  letter-spacing: 0.5px;
}
.release-date {
  font-size: 10px;
  color: var(--text-faint);
}
.release-notes {
  font-size: 11px;
  line-height: 1.8;
  color: var(--text-dim);
}
.release-notes :deep(ul) {
  list-style: none;
  padding: 0;
}
.release-notes :deep(li) {
  padding: 2px 0 2px 12px;
  position: relative;
}
.release-notes :deep(li)::before {
  content: "·";
  position: absolute;
  left: 4px;
  color: var(--text-faint);
}
.release-notes :deep(a) {
  color: var(--accent-dim);
  text-decoration: none;
}
.release-notes :deep(code) {
  background: var(--surface-hover);
  padding: 1px 4px;
  border-radius: 3px;
  font-size: 10px;
}

/* Right panel */
.right {
  flex: 1;
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border: 1px solid var(--border-light);
  border-radius: var(--radius);
  overflow: hidden;
  min-width: 0;
}
.log-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 5px 10px;
  border-bottom: 1px solid var(--border-light);
  font-size: 11px;
  color: var(--text-dim);
}
.log-clear {
  background: transparent;
  border: none;
  color: var(--text-faint);
  cursor: pointer;
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 3px;
  transition: all 0.15s;
}
.log-clear:hover { color: var(--text); background: var(--surface-hover); }
.log-box {
  flex: 1;
  overflow-y: auto;
  padding: 6px 10px;
  font-family: "Cascadia Code", "Consolas", monospace;
  font-size: 11px;
  line-height: 1.7;
}
.log-line {
  display: flex;
  gap: 6px;
  white-space: pre-wrap;
  word-break: break-all;
}
.log-time { color: var(--text-faint); flex-shrink: 0; }
.log-msg { color: var(--text-dim); }
.log-line.success .log-msg { color: var(--text); font-weight: 500; }
.log-line.warning .log-msg { color: var(--accent-dim); }
.log-line.error .log-msg { color: var(--text); font-weight: 600; }
.log-line.info .log-msg { color: var(--text-dim); }
.log-empty { color: var(--text-faint); text-align: center; padding: 12px; }

/* Modal */
.overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.3);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 100;
  backdrop-filter: blur(3px);
}
.modal {
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: 8px;
  width: 400px;
  max-width: 90vw;
  box-shadow: var(--shadow);
}
.modal-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px;
  border-bottom: 1px solid var(--border-light);
  font-size: 13px;
  font-weight: 600;
}
.close {
  background: transparent;
  border: none;
  color: var(--text-dim);
  cursor: pointer;
  font-size: 18px;
  line-height: 1;
  transition: color 0.15s;
}
.close:hover { color: var(--text); }
.modal-body {
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.field { display: flex; flex-direction: column; gap: 4px; }
.label { font-size: 11px; color: var(--text-dim); }
.row { display: flex; gap: 6px; }
.row input {
  flex: 1;
  padding: 6px 8px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 4px;
  color: var(--text);
  font-size: 12px;
  outline: none;
  transition: border-color 0.15s;
  font-family: inherit;
}
.row input:focus { border-color: var(--text-dim); }
.row button {
  padding: 6px 10px;
  background: var(--surface-hover);
  border: 1px solid var(--border);
  border-radius: 4px;
  color: var(--text-dim);
  cursor: pointer;
  font-size: 12px;
  transition: all 0.15s;
}
.row button:hover { background: var(--border); color: var(--text); }
.toggle-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  cursor: pointer;
}
.toggle {
  width: 34px;
  height: 18px;
  border-radius: 9px;
  background: var(--border);
  border: none;
  cursor: pointer;
  position: relative;
  transition: background 0.15s;
  padding: 0;
}
.toggle.on { background: var(--accent); }
.knob {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: var(--bg);
  transition: transform 0.15s;
}
.toggle.on .knob { transform: translateX(16px); }
.modal-foot {
  padding: 10px 14px;
  border-top: 1px solid var(--border-light);
  display: flex;
  justify-content: flex-end;
}
.save {
  padding: 7px 24px;
  background: var(--accent);
  border: none;
  border-radius: 4px;
  color: #fff;
  cursor: pointer;
  font-size: 12px;
  font-weight: 600;
  transition: all 0.15s;
}
.save:hover { background: #333; }

/* Transitions */
.fade-enter-active, .fade-leave-active { transition: all 0.15s; }
.fade-enter-from, .fade-leave-to { opacity: 0; transform: translateY(4px); }
.modal-enter-active, .modal-leave-active { transition: opacity 0.15s; }
.modal-enter-from, .modal-leave-to { opacity: 0; }
</style>
