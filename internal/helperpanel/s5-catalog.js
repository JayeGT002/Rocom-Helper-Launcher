// Read the tables used by Helper's S5 result page, using its current asset
// names. Images stay in the Helper origin until a single portrait is cropped.
const s5Catalog = (() => {
  const scripts = new Map();
  const atlases = new Map();
  const attributes = { 79: "生命", 80: "物攻", 81: "魔攻", 82: "物防", 83: "魔防", 84: "速度" };
  const specialBloodTraits = { 23: "污染", 24: "奇异" };
  let loading;

  function localScript(source) {
    const url = new URL(source, location.href);
    return url.origin === location.origin && /^\/assets\/[\w-]+\.js$/.test(url.pathname) ? url.href : null;
  }

  function readScript(url) {
    if (!scripts.has(url)) {
      const request = fetch(url)
        .then(response => response.ok ? response.text() : "")
        .catch(() => "")
        .then(source => {
          if (!source) scripts.delete(url);
          return source;
        });
      scripts.set(url, request);
    }
    return scripts.get(url);
  }

  function importURLs(source, includeDynamic = false) {
    const imports = includeDynamic
      ? /\b(?:from\s*|import\s*(?:\(\s*)?)["'`]\.\/([\w-]+\.js)["'`]/g
      : /\bfrom\s*["'`]\.\/([\w-]+\.js)["'`]/g;
    return [...new Set([...source.matchAll(imports)].map(([, file]) => localScript("/assets/" + file)))];
  }

  function readImports(source) {
    return Promise.all(importURLs(source).map(readScript));
  }

  async function findRoute() {
    const scanned = new Set();
    async function scan(candidates, followImports) {
      const queue = [...new Set(candidates.filter(url => url && !scanned.has(url)))];
      const queued = new Set(queue);
      let index = 0;
      while (index < queue.length && index < 96) {
        const batch = queue.slice(index, index + 6);
        index += batch.length;
        for (const url of batch) scanned.add(url);
        const sources = await Promise.all(batch.map(readScript));
        for (const source of sources) {
          const route = source.match(/path:\s*["'`]s5box["'`][\s\S]{0,180}?import\(\s*["'`]\.\/([\w-]+\.js)["'`]/);
          if (route) return localScript("/assets/" + route[1]);
          if (!followImports) continue;
          for (const url of importURLs(source, true)) {
            if (!url || queued.has(url)) continue;
            queued.add(url);
            queue.push(url);
          }
        }
      }
      return null;
    }

    // The bootstrap imports the router lazily, after many preloads.
    const entryPoints = Array.from(document.scripts, script => script.src).filter(Boolean).map(localScript);
    const route = await scan(entryPoints, true);
    if (route) return route;
    const resources = performance.getEntriesByType("resource").map(resource => resource.name);
    return scan(resources.reverse().filter(Boolean).map(localScript), false);
  }

  function readSpecies(sources) {
    const byID = new Map();
    const byName = new Map();
    for (const source of sources) {
      for (const [, id, name, options, types, model, fields] of source.matchAll(
        /[,{](\d+):\{id:\d+,name:[`"]([^`"]+)[`"]([^{}]{0,220}?)unit_type:\[([\d,]+)\],[^{}]{0,180}?model_conf:(\d+)([^{}]*)/g,
      )) {
        const measurements = Object.fromEntries(
          [...fields.matchAll(/,(weight_low|weight_high|height_low|height_high):([-\d.eE+]+)(?=,|$)/g)]
            .map(([, key, value]) => [key, Number(value)]),
        );
        const creature = {
          id: Number(id), name, types: types.split(",").map(Number), model: Number(model),
          form: options.match(/\bform:[`"]([^`"]+)[`"]/)?.[1] ?? "",
          ...measurements,
        };
        const existing = byID.get(creature.id);
        if (existing) {
          Object.assign(existing, measurements);
          continue;
        }
        byID.set(creature.id, creature);
        const matches = byName.get(name) ?? [];
        matches.push(creature);
        byName.set(name, matches);
      }
    }
    return { byID, byName };
  }

  function readSprites(sources) {
    for (const source of sources) {
      const symbol = source.match(/[{,]HeadIcon:([\w$]+)\b/)?.[1];
      if (!symbol) continue;
      const key = symbol.replace(/\$/g, "\\$");
      const table = source.match(new RegExp(`(?:var\\s+|[,;])${key}=\\{([^{}]+)\\}`))?.[1];
      if (!table) continue;
      const sprites = new Map();
      for (const [, quoted, plain, values] of table.matchAll(/(?:^|,)\s*(?:["'`]([\w-]+)["'`]|([\w-]+)):\[([^\]]+)\]/g)) {
        const rect = values.split(",").map(Number);
        if (rect.length === 5 && rect.every(value => Number.isSafeInteger(value) && value >= 0) &&
            rect[0] > 0 && rect[1] > 0 && rect[4] <= 64) {
          sprites.set((quoted ?? plain).toLowerCase(), rect);
        }
      }
      if (sprites.size) return sprites;
    }
    return new Map();
  }

  async function findCatalog() {
    const route = await findRoute();
    if (!route) return null;
    const modules = await readImports(await readScript(route));
    const result = modules.find(module => module.includes("season-box-result"));
    if (!result) return null;
    const dependencies = await readImports(result);
    const data = [...modules, ...dependencies];
    const modelTable = data.find(module => module.includes("shiny_icon:") && module.includes("/HeadIcon/"));
    const measurementTable = data.find(module => module.includes(".weight_low") && module.includes(".height_low"));
    const speciesDependencies = await Promise.all(
      [...new Set([modelTable, measurementTable].filter(Boolean))].map(readImports),
    );
    const species = readSpecies([...new Set([...data, ...speciesDependencies.flat()])]);
    const names = new Map();
    const natures = new Map();
    const bloodlines = new Map();
    const models = new Map();
    for (const [, id, name] of result.matchAll(/[,{](\d+):\{name:[`"']([^`"']+)[`"']\}/g)) {
      names.set(Number(id), name);
    }
    for (const module of data) {
      for (const [, id, name, positive, negative] of module.matchAll(
        /[,{](\d+):\{id:\d+,name:[`"']([^`"']+)[`"'],positive_effect:(\d+),[^{}]{0,130}?negative_effect:(\d+)/g,
      )) {
        natures.set(Number(id), {
          name,
          positive: positive !== negative ? attributes[positive] ?? "" : "",
          negative: positive !== negative ? attributes[negative] ?? "" : "",
        });
      }
      for (const [, id, type] of module.matchAll(
        /[,{]\d+:\{id:\d+,blood:(\d+),name:[`"][^`"]+[`"],blood_type:(\d+)/g,
      )) {
        bloodlines.set(Number(id), Number(type));
      }
      for (const [, id, normal, shiny] of module.matchAll(
        /[,{](\d+):\{icon:[`"][^`"]*?\/HeadIcon\/[^.`"]+\.([\w-]+)'[`"](?:,shiny_icon:[`"][^`"]*?\/HeadIcon\/[^.`"]+\.([\w-]+)'[`"])?/g,
      )) {
        models.set(Number(id), { normal, shiny });
      }
    }
    const sprites = readSprites(data);
    const complete = Boolean(names.size && natures.size && bloodlines.size && models.size &&
      species.byID.size && sprites.size);
    return { names, natures, bloodlines, models, species, sprites, complete };
  }

  function load() {
    loading ??= findCatalog().catch(() => null).then(catalog => {
      if (!catalog?.complete) loading = undefined;
      return catalog;
    });
    return loading;
  }

  function sameAppearance(first, second) {
    return first.model === second.model && first.types.length === second.types.length &&
      first.types.every(type => second.types.includes(type));
  }

  function measurementPercent(value, matches, field) {
    const low = matches[0]?.[field + "_low"];
    const high = matches[0]?.[field + "_high"];
    if (!Number.isFinite(value) || !Number.isFinite(low) || !Number.isFinite(high) || low >= high ||
        !matches.every(creature => creature[field + "_low"] === low && creature[field + "_high"] === high)) {
      return null;
    }
    return Math.max(0, Math.min(100, (value - low) / (high - low) * 100));
  }

  function describe(catalog, battleID, pet, shiny) {
    const name = catalog?.names.get(battleID);
    const explicitIDs = [pet.base_conf_id, pet.conf_id, pet.activity_partner_pet_data?.pet_base_id,
      pet.season_add_info?.box_info?.pet_content_id].map(Number).filter(id => Number.isSafeInteger(id) && id > 0);
    const candidates = catalog?.species.byName.get(name) ?? catalog?.species.byName.get(pet.name) ??
      catalog?.species.byName.get(name?.replace(/(?:明雷|暗雷)$/, "")) ?? [];
    const originals = candidates.filter(creature => !creature.form || creature.form === "本来的样子");
    const likely = originals.length ? originals : candidates;
    // The catalog has several IDs for some identical forms. They can share a
    // portrait and type label even when the recognition omits the base ID.
    const sameForm = likely.length && likely.every(creature => sameAppearance(creature, likely[0])) ? likely[0] : undefined;
    const explicit = explicitIDs.map(id => catalog?.species.byID.get(id)).find(Boolean);
    const modelMatches = candidates.filter(creature => creature.model === Number(pet.model_conf));
    const creature = explicit ?? modelMatches[0] ?? sameForm;
    const measurementMatches = explicit ? [explicit] : modelMatches.length ? modelMatches : likely;
    const weightPercent = measurementPercent(pet.weight, measurementMatches, "weight");
    const heightPercent = measurementPercent(pet.height, measurementMatches, "height");
    const types = Array.isArray(pet.unit_type) && pet.unit_type.length ? pet.unit_type.map(Number) : creature?.types ?? [];
    const typeIDs = [...new Set(types.filter(type => Number.isSafeInteger(type) && type > 1))];
    const primaryType = types[0];
    const bloodID = Number(pet.blood_id);
    const bloodType = catalog?.bloodlines.get(bloodID);
    const specialBlood = specialBloodTraits[bloodID];
    const traits = [];
    if (shiny) {
      traits.push("异色");
    } else if (specialBlood) {
      traits.push(specialBlood);
    } else if (bloodType && Number.isSafeInteger(primaryType) && primaryType > 1 && bloodType !== primaryType) {
      traits.push("混血");
    }
    const model = catalog?.models.get(creature?.model ?? Number(pet.model_conf));
    const sprite = (shiny ? catalog?.sprites.get(model?.shiny?.toLowerCase()) : null) ??
      catalog?.sprites.get(model?.normal?.toLowerCase());
    return {
      name: creature?.name || name || (typeof pet.name === "string" ? pet.name.trim().slice(0, 60) : ""),
      speciesIDs: creature
        ? [...new Set([creature.id, ...candidates.filter(candidate => sameAppearance(creature, candidate)).map(candidate => candidate.id)])]
        : explicitIDs,
      types: typeIDs,
      blood_id: Number.isSafeInteger(bloodID) && bloodID > 0 && !(shiny && specialBlood) ? bloodID : null,
      traits,
      weight_percent: weightPercent,
      height_percent: heightPercent,
      weight_medal: weightPercent === null ? null : weightPercent <= 2 ? 1002 : weightPercent >= 98 ? 1001 : null,
      sprite,
    };
  }

  async function portrait(sprite) {
    if (!sprite) return "";
    const [width, height, x, y, sheet] = sprite;
    if (!atlases.has(sheet)) {
      atlases.set(sheet, fetch(`/HeadIcon/sprite-${sheet}.webp`).then(response => {
        if (!response.ok || !response.headers.get("Content-Type")?.startsWith("image/")) throw new Error("Missing atlas");
        return response.blob();
      }).catch(error => {
        atlases.delete(sheet);
        throw error;
      }));
    }
    try {
      const bitmap = await createImageBitmap(await atlases.get(sheet), x, y, width, height, {
        resizeWidth: 48, resizeHeight: 48, resizeQuality: "high",
      });
      const canvas = document.createElement("canvas");
      canvas.width = canvas.height = 48;
      const context = canvas.getContext("2d");
      if (!context) {
        bitmap.close();
        return "";
      }
      context.drawImage(bitmap, 0, 0);
      bitmap.close();
      const uri = canvas.toDataURL("image/webp", 0.82);
      return uri.length <= 4800 && /^data:image\/webp;base64,[A-Za-z0-9+/=]+$/.test(uri) ? uri : "";
    } catch {
      return "";
    }
  }

  return { load, describe, portrait };
})();
