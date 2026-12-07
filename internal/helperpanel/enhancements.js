(() => {
  if (location.origin !== "http://localhost:4939") return;

  const host = document.createElement("rocom-helper-enhancements");
  const shadow = host.attachShadow({ mode: "closed" });
  // Place the enhancement controls in Helper's action group without
  // sharing styles with the rest of the page.
  shadow.innerHTML = `
    <style>
      :host {
        display: inline-flex;
        flex: none;
        --ink: var(--app-color-text, CanvasText);
        --background: var(--app-panel-background-solid, Canvas);
        --accent: var(--app-color-primary, #7567b5);
        --line: color-mix(in srgb, var(--ink) 16%, transparent);
      }
      button { font: inherit; cursor: pointer; color: var(--ink); }
      button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
      .trigger {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        min-height: 32px;
        padding: 0 10px;
        border: 1px solid transparent;
        border-radius: 8px;
        background: transparent;
        font-size: 13px;
        white-space: nowrap;
      }
      .trigger:hover, .trigger[aria-expanded="true"] {
        background: color-mix(in srgb, var(--accent) 12%, transparent);
        border-color: color-mix(in srgb, var(--accent) 24%, transparent);
      }
      .glyph {
        width: 9px;
        height: 9px;
        border: 1.5px solid var(--accent);
        border-radius: 2px;
        transform: rotate(45deg);
      }
      [popover] {
        inset: var(--popover-top) var(--popover-right) auto auto;
        margin: 0;
        width: min(268px, calc(100vw - 16px));
        box-sizing: border-box;
        padding: 14px;
        border: 1px solid var(--line);
        border-radius: 12px;
        background: var(--background);
        color: var(--ink);
        box-shadow: 0 8px 28px #13101d30;
        font: inherit;
        font-size: 13px;
      }
      .feature { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
      .name { font-weight: 650; }
      .switch {
        width: 34px;
        height: 20px;
        padding: 0;
        position: relative;
        border: 1px solid var(--line);
        border-radius: 999px;
        background: color-mix(in srgb, var(--ink) 13%, var(--background));
      }
      .switch[aria-checked="true"] { background: var(--accent); }
      .switch::after {
        content: "";
        position: absolute;
        top: 3px;
        left: 3px;
        width: 12px;
        height: 12px;
        border-radius: 50%;
        background: #fff;
        transition: transform 160ms ease;
      }
      .switch[aria-checked="true"]::after { transform: translateX(14px); }
      .actions { display: flex; gap: 8px; margin-top: 12px; }
      .actions button {
        flex: 1;
        min-height: 30px;
        padding: 3px 8px;
        border: 1px solid var(--line);
        border-radius: 7px;
        background: transparent;
        font-size: 12px;
      }
      .actions button:hover:enabled { background: color-mix(in srgb, var(--accent) 12%, transparent); }
      .actions button:disabled { cursor: default; opacity: .45; }
      .hint { margin: 9px 0 0; font-size: 11px; opacity: .75; }
      @media (prefers-reduced-motion: reduce) { .switch::after { transition: none; } }
    </style>
    <button class="trigger" type="button" aria-haspopup="dialog" aria-expanded="false" popovertarget="enhancements">
      <span class="glyph" aria-hidden="true"></span>增强
    </button>
    <div id="enhancements" popover role="dialog" aria-label="增强功能">
      <div class="feature">
        <span class="name">S5 盒子提醒</span>
        <button id="visible" class="switch" type="button" role="switch" aria-checked="true" aria-label="显示 S5 盒子提醒"></button>
      </div>
      <div class="actions">
        <button id="move" type="button">调整位置</button>
        <button id="reset" type="button">恢复默认</button>
      </div>
      <p id="map-boxes" class="hint">地图盒子等待同步</p>
      <p id="reset-wait" class="hint" hidden>已识别异色，等待大盒子清零。</p>
      <p id="hint" class="hint" hidden>拖动胶囊到合适的位置，然后选择「完成」。</p>
    </div>
  `;

  const trigger = shadow.querySelector(".trigger");
  const popover = shadow.getElementById("enhancements");
  const toggle = shadow.getElementById("visible");
  const move = shadow.getElementById("move");
  const reset = shadow.getElementById("reset");
  const hint = shadow.getElementById("hint");
  const mapBoxes = shadow.getElementById("map-boxes");
  const resetWait = shadow.getElementById("reset-wait");
  const pending = [];

  function positionPopover() {
    const anchor = trigger.getBoundingClientRect();
    popover.style.setProperty("--popover-top", `${Math.round(anchor.bottom + 8)}px`);
    popover.style.setProperty("--popover-right", `${Math.max(8, Math.round(innerWidth - anchor.right))}px`);
  }

  trigger.addEventListener("click", positionPopover);
  popover.addEventListener("toggle", event => {
    trigger.setAttribute("aria-expanded", String(event.newState === "open"));
  });
  window.addEventListener("resize", positionPopover);

  function queueAction(action) {
    if (pending.length < 8) pending.push(action);
  }

  toggle.addEventListener("click", () => queueAction("s5-visibility"));
  move.addEventListener("click", () => queueAction("s5-position"));
  reset.addEventListener("click", () => queueAction("s5-reset-position"));

  window.rocomPanelEnhancements = {
    read(visible, editing) {
      toggle.setAttribute("aria-checked", String(visible));
      move.disabled = reset.disabled = !visible;
      const label = editing ? "完成定位" : "调整位置";
      if (move.textContent !== label) move.textContent = label;
      hint.hidden = !editing;
      const map = window.rocomLauncherS5Map?.();
      const counts = map?.counts;
      const mapText = counts ? `地图已观测 · 大盒子 ${counts.large} · 小盒子 ${counts.small}` : "地图盒子等待同步";
      if (mapBoxes.textContent !== mapText) mapBoxes.textContent = mapText;
      resetWait.hidden = !map?.waiting;
      return pending.splice(0);
    },
  };

  function mount() {
    const actions = document.querySelector(".app-header .header-actions");
    if (actions && host.parentElement !== actions) actions.prepend(host);
  }

  function observeHeader() {
    mount();
    let pendingFrame = false;
    new MutationObserver(() => {
      if (host.isConnected || pendingFrame) return;
      pendingFrame = true;
      requestAnimationFrame(() => {
        pendingFrame = false;
        mount();
      });
    }).observe(document.body, { childList: true, subtree: true });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", observeHeader, { once: true });
  } else {
    observeHeader();
  }
})();
