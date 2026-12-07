// Observe the Helper page's existing subscription so the
// reminder follows the selected account while the user visits any panel page.
(() => {
  if (location.origin !== "http://localhost:4939") return;

  const EventStream = window.EventSource;
  let activeStream;
  let state = { status: "connecting", count: null, battle: null };
  let lastEncounter;
  let caught;
  let authorizedUntil = 0;
  let authorizationRequest = 0;
  const resetEncounters = new Map();
  const accountMaps = new Map();
  let activeMap;
  window.rocomLauncherS5Map = () => {
    const visible = activeMap?.boxes.view();
    return {
      counts: visible?.complete ? { large: visible.large, small: visible.small } : null,
      waiting: Boolean(activeMap && (activeMap.pending.size || activeMap.unplaced)),
    };
  };
  window.rocomLauncherS5 = () => {
    if (!state.battle) {
      if (caught?.expires > Date.now()) {
        const { avatar, blood_id, traits } = caught.encounter;
        return JSON.stringify({
          ...state,
          status: "caught",
          caught_avatar: avatar,
          caught_blood_id: blood_id,
          caught_traits: traits.filter(trait => trait !== "混血"),
        });
      }
      return JSON.stringify(state);
    }
    const {
      natureID, nature, speciesIDs,
      weight, height, voice, weight_percent, height_percent, voice_percent, weight_medal, voice_medal,
      ...battle
    } = state.battle;
    const authorized = authorizedUntil > Date.now();
    return JSON.stringify({
      ...state,
      battle: {
        ...battle,
        nature: authorized && natureID ? nature ?? { name: `#${natureID}` } : null,
        weight: authorized ? weight : null,
        height: authorized ? height : null,
        voice: authorized ? voice : null,
        weight_percent: authorized ? weight_percent : null,
        height_percent: authorized ? height_percent : null,
        voice_percent: authorized ? voice_percent : null,
        weight_medal: authorized ? weight_medal : null,
        voice_medal: authorized ? voice_medal : null,
      },
    });
  };

  async function refreshAuthorization() {
    const version = ++authorizationRequest;
    try {
      const response = await fetch("/api/special-features", { cache: "no-store" });
      if (!response.ok) throw new Error("Feature status unavailable");
      const result = await response.json();
      if (version === authorizationRequest) {
        const enabled = Boolean(result.machine_token) && result.enabled === true && result.binding_state === "bound";
        authorizedUntil = enabled ? Number(result.expires_at) * 1000 : 0;
      }
    } catch {
      if (version === authorizationRequest) authorizedUntil = 0;
    }
  }

  function readEvent(event, uid) {
    try {
      const message = JSON.parse(event.data);
      const eventUID = String(message.uid);
      if (eventUID === uid || eventUID === "0") return message.data;
    } catch {
      // The Helper may send non-JSON keepalives.
    }
  }

  function boxCount(value) {
    if (value == null) return null;
    const count = Number(value);
    return Number.isFinite(count) && count >= 0 ? Math.trunc(count) : null;
  }

  function voiceMedal(value) {
    if (value >= -100 && value <= -96) return 1025;
    if (value >= 96 && value <= 100) return 1026;
    return null;
  }

  async function enrichBattle(battle, pet) {
    const relevant = () => state.battle === battle || lastEncounter?.encounter === battle || caught?.encounter === battle;
    for (const delay of [0, 300, 900]) {
      if (delay) await new Promise(resolve => setTimeout(resolve, delay));
      if (!relevant()) return;
      const catalog = await s5Catalog.load();
      if (!relevant()) return;
      if (!catalog) continue;
      const { sprite, ...details } = s5Catalog.describe(catalog, battle.id, pet, battle.shiny);
      Object.assign(battle, details);
      battle.nature = catalog.natures.get(battle.natureID) ?? null;
      if (sprite && !battle.avatar) battle.avatar = await s5Catalog.portrait(sprite);
      if (catalog.complete && (!sprite || battle.avatar)) return;
    }
  }

  function receiveBattle(data) {
    if (!Number.isSafeInteger(data?.battle_cfg_id) || !data.pet || typeof data.pet !== "object") return;
    const { pet } = data;
    const voice = Number.isFinite(pet.voice) ? pet.voice : null;
    const natureID = Number(pet.nature);
    const mutation = Number(pet.mutation_type);
    const shiny = typeof data.is_shiny === "boolean" ? data.is_shiny :
      Number.isSafeInteger(mutation) && (mutation & 1) === 1;
    const battle = {
      id: data.battle_cfg_id,
      name: "",
      shiny,
      level: Number.isSafeInteger(pet.level) ? pet.level : null,
      gender: pet.gender === 1 ? "雄性" : pet.gender === 2 ? "雌性" : "",
      weight: Number.isFinite(pet.weight) ? pet.weight / 1000 : null,
      height: Number.isFinite(pet.height) ? pet.height / 100 : null,
      voice,
      voice_percent: voice === null ? null : Math.max(0, Math.min(100, (voice + 100) / 2)),
      voice_medal: voice === null ? null : voiceMedal(voice),
      natureID: Number.isSafeInteger(natureID) && natureID > 0 ? natureID : null,
      nature: null,
      avatar: "",
    };
    lastEncounter = caught = undefined;
    state.battle = battle;
    state.status = "waiting";
    const { sprite, ...details } = s5Catalog.describe(null, battle.id, pet, shiny);
    Object.assign(battle, details);
    void enrichBattle(battle, pet);
    return battle;
  }

  function receiveCapture(event, uid) {
    const entry = readEvent(event, uid);
    const pet = entry?.data;
    const encounter = state.battle ?? (lastEncounter?.expires > Date.now() ? lastEncounter.encounter : null);
    if (!pet || !encounter || !Number.isFinite(Number(entry.catch_time))) return;
    const ids = [pet.base_conf_id, pet.conf_id].map(Number).filter(id => Number.isSafeInteger(id) && id > 0);
    const matches = ids.length && encounter.speciesIDs.length
      ? ids.some(id => encounter.speciesIDs.includes(id))
      : !!encounter.name && pet.name === encounter.name;
    if (matches) caught = { encounter, expires: Date.now() + 5000 };
  }

  window.EventSource = class extends EventStream {
    constructor(address, options) {
      super(address, options);
      const source = new URL(this.url);
      const uid = source.searchParams.get("uid");
      if (source.origin !== location.origin || source.pathname !== "/api/events" || !uid) return;

      activeStream = this;
      const map = accountMaps.get(uid) ?? { boxes: newS5MapBoxes(), pending: new Map(), unplaced: null };
      accountMaps.set(uid, map);
      activeMap = map;
      map.boxes.disconnect();
      state = { status: "connecting", count: null, battle: null };
      lastEncounter = caught = undefined;
      let countVersion = 0;
      let resetVersion = 0;
      this.addEventListener("ready", async () => {
        if (activeStream !== this) return;
        state.status = "waiting";
        void refreshAuthorization();
        void s5Catalog.load();
        const version = ++countVersion;
        try {
          const query = new URLSearchParams({ uid });
          const response = await fetch("/api/memory/s3box.count?" + query, { cache: "no-store" });
          if (!response.ok) return;
          const { latest } = await response.json();
          if (activeStream === this && countVersion === version) state.count = boxCount(latest) ?? 0;
        } catch {
          // A later count event can fill the count after a failed snapshot.
        }
      });
      this.addEventListener("s3box.count", event => {
        if (activeStream !== this) return;
        const count = boxCount(readEvent(event, uid));
        if (count === null) return;
        countVersion++;
        state.count = count;
      });
      const resetIfCleared = async () => {
        const scene = map.boxes.view();
        if (!scene?.complete || scene.large !== 0 || scene.clearedAt === null) return;
        const shinyAt = map.pending.get(scene.key);
        // The map may report the last box's removal immediately before recognition.
        if (shinyAt === undefined || scene.clearedAt < shinyAt - 5000) return;
        map.pending.delete(scene.key);
        map.boxes.consumeClear();
        delete state.reset_unconfirmed;
        const version = countVersion;
        const reset = ++resetVersion;
        try {
          const response = await fetch("/api/s3box/count/reset?" + new URLSearchParams({ uid }), {
            method: "POST",
            headers: { Accept: "application/json" },
            signal: AbortSignal.timeout(5000),
          });
          if (!response.ok) throw new Error("Box reset request failed");
          const { count } = await response.json();
          const remaining = boxCount(count);
          if (remaining === null) throw new Error("Box reset returned an unknown count");
          if (activeStream === this && resetVersion === reset && countVersion === version) {
            // Helper's page and the island both listen to this count event.
            this.dispatchEvent(new MessageEvent("s3box.count", { data: JSON.stringify({ uid, data: remaining }) }));
          }
        } catch {
          // A missing response can follow a successful reset. Avoid sending it twice.
          if (activeStream === this && resetVersion === reset) state.reset_unconfirmed = true;
        }
      };
      this.addEventListener("map.data", event => {
        if (activeStream !== this) return;
        const delta = readEvent(event, uid);
        if (delta?.kind === "map_runtime_reset" ||
            (delta?.kind === "map_transient_user_removed" && String(delta.uid) === uid)) {
          map.boxes.clear();
          map.pending.clear();
          map.unplaced = null;
          return;
        }
        if (delta?.kind !== "map_transient_objects_delta" || String(delta.uid) !== uid) return;
        map.boxes.receive(delta);
        const scene = map.boxes.view();
        if (scene && map.unplaced !== null && state.battle?.shiny) {
          map.pending.set(scene.key, map.unplaced);
          map.unplaced = null;
        }
        void resetIfCleared();
      });
      this.addEventListener("s3box.enter", event => {
        if (activeStream !== this) return;
        const data = readEvent(event, uid);
        const battle = receiveBattle(data);
        if (!battle) return;
        if (!battle.shiny) {
          resetEncounters.delete(uid);
          map.unplaced = null;
          return;
        }
        // A reconnect can replay the current box on a replacement EventSource.
        const encounter = JSON.stringify(data);
        if (resetEncounters.get(uid) === encounter) return;
        resetEncounters.set(uid, encounter);
        const scene = map.boxes.view();
        if (scene) map.pending.set(scene.key, Date.now());
        else map.unplaced = Date.now();
        void resetIfCleared();
      });
      this.addEventListener("s3box.finish", event => {
        if (activeStream !== this || readEvent(event, uid) === undefined) return;
        resetEncounters.delete(uid);
        map.unplaced = null;
        if (state.battle) lastEncounter = { encounter: state.battle, expires: Date.now() + 3000 };
        state.battle = null;
      });
      this.addEventListener("pet_info.catch", event => {
        if (activeStream === this) receiveCapture(event, uid);
      });
      this.addEventListener("special_features.changed", () => {
        if (activeStream === this) void refreshAuthorization();
      });
      this.addEventListener("error", () => {
        if (activeStream !== this) return;
        countVersion++;
        map.boxes.disconnect();
        state.status = "reconnecting";
        state.battle = null;
        lastEncounter = caught = undefined;
      });
    }

    close() {
      if (activeStream === this) {
        activeStream = undefined;
        activeMap.boxes.disconnect();
        activeMap = undefined;
        state = { status: "connecting", count: null, battle: null };
        lastEncounter = caught = undefined;
      }
      super.close();
    }
  };
})();
