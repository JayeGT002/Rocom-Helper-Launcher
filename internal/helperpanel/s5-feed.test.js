import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { runInNewContext } from "node:vm";

const preload = ["s5-catalog.js", "s5-map-boxes.js", "s5-feed.js"]
  .map(name => readFileSync(new URL(name, import.meta.url), "utf8")).join("\n");
const origin = "http://localhost:4939";

function makePanel(fetch, crops = [], resources = []) {
  class EventSource extends EventTarget {
    constructor(address) {
      super();
      this.url = new URL(address, origin).href;
    }

    close() {}

    send(type, uid, data) {
      this.dispatchEvent(new MessageEvent(type, { data: JSON.stringify({ uid, data }) }));
    }
  }
  const window = { EventSource };
  runInNewContext(preload, {
    window,
    URL,
    URLSearchParams,
    MessageEvent,
    AbortSignal,
    setTimeout,
    location: new URL(origin),
    document: {
      scripts: [{ src: origin + "/assets/entry.js" }],
      createElement: tag => {
        assert.equal(tag, "canvas");
        return {
          getContext: () => ({ drawImage() {} }),
          toDataURL: () => "data:image/webp;base64,dGVzdA==",
        };
      },
    },
    performance: { getEntriesByType: () => resources.map(name => ({ name })) },
    createImageBitmap: async (blob, ...args) => {
      crops.push(args);
      return { close() {} };
    },
    fetch,
  });
  return {
    subscribe: uid => new window.EventSource("/api/events?uid=" + uid),
    snapshot: () => JSON.parse(window.rocomLauncherS5()),
    map: () => JSON.parse(JSON.stringify(window.rocomLauncherS5Map())),
  };
}

function mapUpdate(stream, revision, operations, options = {}) {
  stream.send("map.data", "0", {
    kind: "map_transient_objects_delta",
    uid: "101", scene: { res_id: 123 }, epoch: 1, revision, operations,
    ...options,
  });
}

function box(actor_id, chess_drop_dice = true) {
  return { type: "upsert", actor: { actor_id, cfg_id: 29401, chess_drop_dice } };
}

test("reads the selected account's events and resolves the authorized nature from the local page", async () => {
  const assets = new Map([
    [origin + "/assets/entry.js", "const start = () => import(`./bootstrap.js`);"],
    [origin + "/assets/bootstrap.js", "const start = () => import(`./routes.js`);"],
    [origin + "/assets/routes.js", "path:`s5box`,component:()=>import(`./s5-page.js`)"],
    [origin + "/assets/s5-page.js", "import{r}from`./s5-result.js`;"],
    [origin + "/assets/s5-result.js", "import{n}from`./nature.js`; import{b}from`./blood.js`; import{m}from`./sprites.js`; import{p}from`./measurements.js`; const ids={42:{name:`测试宠物`}}; const label=`season-box-result`;"],
    [origin + "/assets/nature.js", "const traits={1:{id:1,name:`大胆`,positive_effect:80,positive_effect_proportion:1e3,positive_effect_grow:200,negative_effect:82,negative_effect_proportion:1e3}},models={71:{icon:`Texture2D'/Game/HeadIcon/500.500'`,shiny_icon:`Texture2D'/Game/HeadIcon/501.501'`}};"],
    [origin + "/assets/measurements.js", "import{s}from`./species.js`; const p = x => [x.weight_low, x.height_low];"],
    [origin + "/assets/species.js", "const x={99:{id:99,name:`测试宠物`,form:`本来的样子`,unit_type:[4,6],pet_feature:1,model_conf:71,weight_low:1e3,weight_high:2e3,height_low:60,height_high:100},9999:{id:9999,name:`测试宠物`,unit_type:[4,6],model_conf:71,weight_low:1e3,weight_high:2e3,height_low:60,height_high:100},777:{id:777,name:`测试异形`,unit_type:[4,6],model_conf:71,weight_low:2000,weight_high:3000,height_low:60,height_high:100},778:{id:778,name:`测试异形`,unit_type:[4,6],model_conf:71,weight_low:2500,weight_high:3500,height_low:60,height_high:100}};"],
    [origin + "/assets/blood.js", "const x={3:{id:3,blood:3,name:`火系血脉`,blood_type:4},5:{id:5,blood:5,name:`光系血脉`,blood_type:6},23:{id:23,blood:23,name:`污染血脉`,blood_type:1},24:{id:24,blood:24,name:`奇异血脉`,blood_type:1}};"],
    [origin + "/assets/sprites.js", "var h={500:[128,128,130,0,0],501:[128,128,260,130,2]}; const groups={HeadIcon:h};"],
  ]);
  const resources = Array.from({ length: 120 }, (_, index) => origin + `/assets/preload-${index}.js`);
  const crops = [];
  let authorized = true;
  const panel = makePanel(async url => {
    if (url === "/api/special-features") return {
      ok: true,
      json: async () => ({
        enabled: authorized,
        machine_token: "fixture",
        binding_state: "bound",
        expires_at: Date.now() / 1000 + 60,
      }),
    };
    if (url.startsWith("/api/memory/s3box.count?")) return { ok: true, json: async () => ({ latest: 7 }) };
    if (/^\/HeadIcon\/sprite-[02]\.webp$/.test(url)) {
      return { ok: true, headers: new Headers({ "Content-Type": "image/webp" }), blob: async () => new Blob() };
    }
    return { ok: assets.has(url), text: async () => assets.get(url) };
  }, crops, resources);
  const stream = panel.subscribe("101");
  stream.dispatchEvent(new Event("ready"));
  await new Promise(setImmediate);
  assert.deepEqual(panel.snapshot(), { status: "waiting", count: 7, battle: null });

  stream.send("s3box.enter", "101", {
    battle_cfg_id: 42,
    is_shiny: true,
    pet: { gender: 2, weight: 1980, height: 70, level: 15, voice: 96, nature: 1, blood_id: 5 },
  });
  assert.deepEqual(panel.snapshot().battle.traits, ["异色"]);
  stream.send("s3box.count", "999", 88);
  stream.send("s3box.count", "101", 8);
  await new Promise(setImmediate);
  assert.deepEqual(panel.snapshot(), {
    status: "waiting",
    count: 8,
    battle: {
      id: 42, name: "测试宠物", shiny: true, level: 15, gender: "雌性", weight: 1.98, height: 0.7, voice: 96,
      weight_percent: 98, height_percent: 25, voice_percent: 98, weight_medal: 1001, voice_medal: 1026,
      nature: { name: "大胆", positive: "物攻", negative: "物防" },
      types: [4, 6], blood_id: 5, traits: ["异色"], avatar: "data:image/webp;base64,dGVzdA==",
    },
  });
  assert.deepEqual(crops[0].slice(0, 4), [260, 130, 128, 128]);
  authorized = false;
  stream.send("special_features.changed", 0, null);
  await new Promise(setImmediate);
  assert.equal(panel.snapshot().battle.nature, null);
  assert.equal(panel.snapshot().battle.weight, null);
  for (const field of ["height", "voice", "weight_percent", "height_percent", "voice_percent", "weight_medal", "voice_medal"]) {
    assert.equal(panel.snapshot().battle[field], null, field);
  }
  stream.send("s3box.finish", 0, null);
  assert.equal(panel.snapshot().battle, null);
  stream.send("pet_info.catch", "101", { catch_time: 1, data: { base_conf_id: 100 } });
  assert.equal(panel.snapshot().caught_avatar, undefined);
  stream.send("pet_info.catch", "101", { catch_time: 1, data: { base_conf_id: 9999 } });
  assert.equal(panel.snapshot().caught_avatar, "data:image/webp;base64,dGVzdA==");
  assert.equal(panel.snapshot().status, "caught");
  assert.equal(panel.snapshot().caught_blood_id, 5);
  assert.deepEqual(panel.snapshot().caught_traits, ["异色"]);

  const bloodlineCases = [
    { blood: 3, types: [4, 6], traits: [] },
    { blood: 3, types: [6, 4], traits: ["混血"] },
    { blood: 5, types: [], traits: ["混血"] },
    { blood: 5, types: [0, 4], traits: [] },
    { blood: 23, types: [4, 6], traits: ["污染"] },
    { blood: 24, types: [4, 6], traits: ["奇异"] },
    { blood: 24, types: [4, 6], shiny: true, traits: ["异色"] },
  ];
  for (const { blood, types, shiny = false, traits } of bloodlineCases) {
    stream.send("s3box.enter", "101", {
      battle_cfg_id: 42, is_shiny: shiny, pet: { base_conf_id: 99, blood_id: blood, unit_type: types },
    });
    await new Promise(setImmediate);
    assert.equal(panel.snapshot().battle.blood_id, shiny ? null : blood);
    assert.deepEqual(panel.snapshot().battle.traits, traits);
  }

  authorized = true;
  stream.send("special_features.changed", 0, null);
  stream.send("s3box.enter", "101", {
    battle_cfg_id: 42, pet: { base_conf_id: 99, weight: 1020, height: 60, voice: -96 },
  });
  await new Promise(setImmediate);
  assert.equal(panel.snapshot().battle.weight_percent, 2);
  assert.equal(panel.snapshot().battle.height_percent, 0);
  assert.equal(panel.snapshot().battle.weight_medal, 1002);
  assert.equal(panel.snapshot().battle.voice, -96);
  assert.equal(panel.snapshot().battle.voice_percent, 2);
  assert.equal(panel.snapshot().battle.voice_medal, 1025);

  stream.send("s3box.enter", "101", {
    battle_cfg_id: 43, pet: { name: "测试异形", weight: 2000, height: 100, voice: -95 },
  });
  await new Promise(setImmediate);
  assert.equal(panel.snapshot().battle.weight, 2);
  assert.equal(panel.snapshot().battle.weight_percent, null);
  assert.equal(panel.snapshot().battle.height_percent, 100);
  assert.equal(panel.snapshot().battle.voice_medal, null);

  const next = panel.subscribe("102");
  stream.send("s3box.count", "101", 9);
  stream.close();
  assert.deepEqual(panel.snapshot(), { status: "connecting", count: null, battle: null });
  next.dispatchEvent(new Event("error"));
  assert.equal(panel.snapshot().status, "reconnecting");
});

test("a delayed counter snapshot cannot overwrite a newer event", async () => {
  let complete;
  const panel = makePanel(url => url.startsWith("/api/memory/s3box.count?")
    ? new Promise(resolve => { complete = resolve; })
    : Promise.resolve({ ok: false }));
  const stream = panel.subscribe("101");
  stream.dispatchEvent(new Event("ready"));
  stream.send("s3box.count", "101", 11);
  complete({ ok: true, json: async () => ({ latest: 10 }) });
  await new Promise(setImmediate);
  assert.equal(panel.snapshot().count, 11);
});

test("resets once after a shiny encounter and confirmed depletion of the same scene's large boxes", async () => {
  const requests = [];
  let finishReset;
  const panel = makePanel((url, options) => {
    if (url.startsWith("/api/s3box/count/reset?")) {
      requests.push([url, options]);
      return new Promise(resolve => { finishReset = resolve; });
    }
    return Promise.resolve({ ok: false });
  });
  const shiny = { battle_cfg_id: 42, is_shiny: true, pet: { nature: 1 } };
  const stream = panel.subscribe("101");
  stream.send("s3box.count", "101", 54);
  assert.equal(panel.map().counts, null);
  mapUpdate(stream, 1, [box("1"), box("2"), box("3", false)], { snapshot: true });
  assert.deepEqual(panel.map().counts, { large: 2, small: 1 });
  stream.send("s3box.enter", "999", shiny);
  stream.send("s3box.enter", "101", { ...shiny, is_shiny: false });
  assert.equal(requests.length, 0);

  stream.send("s3box.enter", "101", shiny);
  stream.send("s3box.enter", "101", shiny);
  assert.equal(requests.length, 0);
  assert.equal(panel.map().waiting, true);
  // The first box left the viewport; the second box was consumed.
  mapUpdate(stream, 2, [{ type: "remove", actor_id: "1" }, { type: "meteor-remove", actor_id: "2" }]);
  assert.deepEqual(panel.map().counts, { large: 1, small: 1 });
  assert.equal(requests.length, 0);
  mapUpdate(stream, 3, [{ type: "meteor-remove", actor_id: "1" }], { uid: "999" });
  assert.equal(requests.length, 0);
  mapUpdate(stream, 3, [{ type: "meteor-remove", actor_id: "1" }]);
  assert.deepEqual(panel.map().counts, { large: 0, small: 1 });
  assert.equal(requests.length, 1);
  assert.equal(requests[0][0], "/api/s3box/count/reset?uid=101");
  assert.equal(requests[0][1].method, "POST");
  assert.equal(requests[0][1].headers.Accept, "application/json");
  finishReset({ ok: true, json: async () => ({ count: 0 }) });
  await new Promise(setImmediate);
  assert.equal(panel.snapshot().count, 0);

  stream.close();
  const reconnected = panel.subscribe("101");
  reconnected.send("s3box.enter", "101", shiny);
  mapUpdate(reconnected, 4, [], { snapshot: true });
  assert.equal(requests.length, 1);
  reconnected.send("s3box.finish", "101", null);
  // The map can report the final removal before the recognition arrives.
  mapUpdate(reconnected, 5, [box("4")]);
  mapUpdate(reconnected, 6, [{ type: "meteor-remove", actor_id: "4" }]);
  assert.equal(requests.length, 1);
  reconnected.send("s3box.enter", "101", shiny);
  assert.equal(requests.length, 2);
  reconnected.send("s3box.count", "101", 1);
  finishReset({ ok: true, json: async () => ({ count: 0 }) });
  await new Promise(setImmediate);
  assert.equal(panel.snapshot().count, 1);

  reconnected.send("s3box.finish", "101", null);
  mapUpdate(reconnected, 7, [box("5")]);
  reconnected.send("s3box.enter", "101", shiny);
  mapUpdate(reconnected, 8, [{ type: "meteor-remove", actor_id: "5" }]);
  finishReset({ ok: false });
  await new Promise(setImmediate);
  reconnected.send("s3box.enter", "101", shiny);
  assert.equal(requests.length, 3);
  assert.equal(panel.snapshot().reset_unconfirmed, true);
  assert.equal(panel.snapshot().count, 1);
  reconnected.close();
});

test("unknown, incomplete and other-scene map counts do not trigger a reset", async () => {
  const requests = [];
  const panel = makePanel(url => {
    if (url.startsWith("/api/s3box/count/reset?")) requests.push(url);
    return Promise.resolve({ ok: false });
  });
  const stream = panel.subscribe("101");
  mapUpdate(stream, 1, [box("1")], { snapshot: true });
  stream.send("s3box.enter", "101", { battle_cfg_id: 42, is_shiny: true, pet: {} });
  mapUpdate(stream, 2, [box("2")], { scene: { res_id: 456 }, snapshot: true });
  mapUpdate(stream, 3, [{ type: "meteor-remove", actor_id: "2" }], { scene: { res_id: 456 } });
  assert.equal(requests.length, 0);
  assert.deepEqual(panel.map().counts, { large: 0, small: 0 });
  // Revision 4 was missed. Depletion must not be inferred on the incomplete data.
  mapUpdate(stream, 5, [{ type: "meteor-remove", actor_id: "1" }]);
  assert.equal(panel.map().counts, null);
  assert.equal(panel.map().waiting, true);
  assert.equal(requests.length, 0);
  stream.close();
});
