// Follow the Helper map's observed Dragon Chess actors, including actors
// that left the current view. Only meteor-remove confirms a box is gone.
const newS5MapBoxes = () => {
  const historyLifetime = 4 * 60 * 60 * 1000;
  const scenes = new Map();
  let current;

  function leaveView(scene, now) {
    if (!scene) return;
    for (const actor of scene.actors.values()) actor.leftAt ??= now;
  }

  function prune(scene, now) {
    for (const [id, actor] of scene.actors) {
      if (actor.leftAt !== null && now - actor.leftAt >= historyLifetime) scene.actors.delete(id);
    }
    for (const [id, at] of scene.removed) {
      if (now - at >= historyLifetime) scene.removed.delete(id);
    }
  }

  function disconnect() {
    leaveView(current?.scene, Date.now());
    current = undefined;
  }

  function clear() {
    disconnect();
    scenes.clear();
  }

  function receive(delta) {
    if (!Number.isSafeInteger(delta.epoch) || !Number.isSafeInteger(delta.revision) || !Array.isArray(delta.operations)) return;
    if (current && (delta.epoch < current.epoch ||
        (delta.epoch === current.epoch && delta.revision <= current.revision))) return;
    if (!Number.isSafeInteger(delta.scene?.res_id) || delta.scene.res_id <= 0) {
      disconnect();
      return;
    }

    const key = JSON.stringify(Object.entries(delta.scene).sort(([a], [b]) => a.localeCompare(b)));
    const continuous = current?.key === key && current.epoch === delta.epoch &&
      delta.revision === current.revision + 1 && !delta.reset;
    const complete = delta.snapshot === true || (continuous && current.complete);
    const now = Date.now();
    if (!continuous) leaveView(current?.scene, now);
    let scene = scenes.get(key);
    if (!scene) scenes.set(key, scene = { actors: new Map(), removed: new Map(), clearedAt: null });
    prune(scene, now);
    current = { key, complete: Boolean(complete), epoch: delta.epoch, revision: delta.revision, scene };

    let removedLarge = false;
    for (const operation of delta.operations) {
      const actor = operation?.actor;
      const id = String(operation?.type === "upsert" ? actor?.actor_id : operation?.actor_id);
      if (!/^\d+$/.test(id)) continue;
      const previous = scene.actors.get(id);
      if (operation.type === "meteor-remove") {
        removedLarge ||= previous?.large === true;
        scene.actors.delete(id);
        scene.removed.set(id, now);
      } else if (operation.type === "remove" && previous) {
        previous.leftAt ??= now;
      } else if (operation.type === "upsert" && !scene.removed.has(id) &&
          (actor.cfg_id === 29401 || actor.cfg_id === 29402)) {
        const large = actor.chess_drop_dice === true || (actor.chess_drop_dice === undefined && previous?.large === true);
        scene.actors.set(id, { large, leftAt: null });
      }
    }
    const { large } = view();
    if (large > 0) scene.clearedAt = null;
    if (removedLarge && large === 0 && complete) scene.clearedAt = now;
  }

  function view() {
    if (!current) return null;
    let large = 0;
    let small = 0;
    const now = Date.now();
    for (const actor of current.scene.actors.values()) {
      if (actor.leftAt !== null && now - actor.leftAt >= historyLifetime) continue;
      if (actor.large) large++;
      else small++;
    }
    return { key: current.key, complete: current.complete, large, small, clearedAt: current.scene.clearedAt };
  }

  function consumeClear() {
    if (current) current.scene.clearedAt = null;
  }

  return { receive, disconnect, clear, view, consumeClear };
};
