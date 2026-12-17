/* --------------------------- Timeline page --------------------------- */
/* One timeline of the whole model: chapters left to right, one tile per slice, lanes
   = actors or teams. Zoom has three stops, each a real layout (no scaling): the whole
   story, the slices, the detail with command and event. Scrolling is native.

   A host page can set window.EMC_TIMELINE before this script runs:
     groups:   [{title, subtitle, chapters:[chapterId, ...]}]   chapters grouped under a heading
     presets:  [{name, zoom:1|2|3, lanes:"actor"|"team"|"none", focus:""|"questions"|"security"}]
     security: {tags:[...], tagPrefixes:[...], text:"regex"}      what marks a security stake
   Without a config the page shows every chapter under one heading and marks a security
   stake on the tag "security" or a tag starting with "sr-". */
(function(){
  const E = window.EMC;
  if(!E) return;
  const M = E.FULL_MODEL;
  const SHIELD = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 0 1.5 2.6v4.7c0 4 2.7 7 6.5 8.7 3.8-1.7 6.5-4.7 6.5-8.7V2.6z"/></svg>';
  const CW = [0, 0, 34, 158], ROWH = [0, 0, 34, 82], TILE = [0, 0, {w:28, h:26}, {w:150, h:70}];
  const STATUSES = ["done", "in_progress", "planned"];
  let host, sc, sheet, tip, info, frame, built = false, LY = null;
  let D = null;   // derived data
  const S = {st:2, l:"actor", f:"", actor:"", iso:false, sel:null, selCh:null, preset:-1};

  const cfg = () => {
    const c = window.EMC_TIMELINE || {};
    return {groups:c.groups || null, presets:c.presets || null,
      security:Object.assign({tags:["security"], tagPrefixes:["sr-"], text:null}, c.security || {})};
  };

  /* ---- data ---- */
  const plain = text => String(text || "").replace(/\[([^\]]+)\]\([^)]*\)/g, "$1").replace(/[`*_]/g, "").trim();
  function chapterTexts(description){
    const d = String(description || "");
    const grab = label => { const m = d.match(new RegExp("\\*\\*" + label + ":\\*\\*\\s*([^\\n]*)")); return m ? plain(m[1]) : ""; };
    let ux = grab("UX");
    if(!ux) ux = plain((d.split(/\n/).find(line => line.trim()) || ""));
    return {ux, end:grab("At the end")};
  }
  function prepare(){
    const c = cfg();
    const sliceById = new Map(M.slices.map(s => [s.id, s]));
    const elementSlice = {};
    M.slices.forEach(s => (s.elements || []).forEach(e => { elementSlice[e.id] = s.id; }));
    const questions = {};
    (M.hotspots || []).forEach(h => {
      if(h.status === "resolved") return;
      const id = sliceById.has(h.onId) ? h.onId : (elementSlice[h.onId] || (String(h.onId || "").startsWith("slice__") ? String(h.onId).slice(7) : null));
      if(id && sliceById.has(id)) (questions[id] = questions[id] || []).push(h);
    });
    const re = c.security.text ? new RegExp(c.security.text, "g") : null;
    const info = {};
    sliceById.forEach((s, id) => {
      const els = s.elements || [];
      const actorEl = els.find(e => e.actor);
      const actorId = actorEl ? actorEl.actor : null;
      const events = els.filter(e => e.kind === "event" && !e.given);
      const command = els.find(e => e.kind === "command");
      const tags = els.flatMap(e => e.tags || []);
      const refs = [];
      tags.forEach(t => { if(c.security.tags.includes(t) || c.security.tagPrefixes.some(p => t.startsWith(p))) refs.push(t); });
      if(re) (String(s.description || "").match(re) || []).forEach(r => refs.push(r));
      info[id] = {
        slice:s, actorId:actorId, actor: actorId ? ((M.actors || {})[actorId] || {}).title || actorId : "No actor",
        team: s.owner || "No owner", type: s.type === "translation" ? "automation" : s.type,
        external: events.length > 0 && events.every(e => e.external),
        cmd: command ? command.title : "", evt: events[0] ? events[0].title : (els.find(e => e.kind === "readmodel") || {}).title || "",
        status: s.status || "created", questions: questions[id] || [], security: [...new Set(refs)],
      };
    });
    const hdoc = new Map((M.chapters || []).map(ch => [ch.id, ch.description]));
    const chapters = E.chapters.filter(ch => !ch.ui || ch.slices.length).map((ch, i) => {
      const t = chapterTexts(hdoc.get(ch.id));
      return {id:ch.id, n:i + 1, title:ch.ui ? ch.title : ch.title.replace(/^\s*\d+[.)]\s+/, ""), slices:ch.slices.filter(id => info[id]), ux:t.ux, end:t.end, ui:ch.ui};
    });
    let groups = c.groups;
    if(!groups || !groups.length) groups = [{title:M.title || "Story", subtitle:"", chapters:chapters.map(ch => ch.id)}];
    const placed = new Set(groups.flatMap(g => g.chapters));
    const rest = chapters.filter(ch => !placed.has(ch.id)).map(ch => ch.id);
    if(rest.length) groups = groups.concat([{title:"Other", subtitle:"", chapters:rest}]);
    const actors = []; chapters.forEach(ch => ch.slices.forEach(id => { if(!actors.includes(info[id].actor)) actors.push(info[id].actor); }));
    return {cfg:c, info, chapters, groups, actors, byId:new Map(chapters.map(ch => [ch.id, ch])),
      tot:{q:Object.values(info).reduce((a, i) => a + i.questions.length, 0), s:Object.values(info).filter(i => i.security.length).length}};
  }
  const secOn = i => i.security.length > 0;
  const dimmed = i => (S.actor && !S.iso && i.actor !== S.actor) || (S.f === "questions" && !i.questions.length) || (S.f === "security" && !secOn(i));
  const counts = ch => { const r = {done:0, in_progress:0, planned:0, other:0}; ch.slices.forEach(id => { const s = D.info[id].status; r[STATUSES.includes(s) ? s : "other"]++; }); return r; };
  const chQ = ch => ch.slices.reduce((a, id) => a + D.info[id].questions.length, 0);
  const chS = ch => ch.slices.filter(id => secOn(D.info[id])).length;
  const hue = s => E.statusVar(s || "created");
  function chStat(ch){ const n = counts(ch); return ch.slices.length + " slices · " + n.done + " done · " + n.in_progress + " in progress · " + n.planned + " planned"; }
  function pbar(ch){
    const n = counts(ch), t = Math.max(1, ch.slices.length);
    return '<div class="tl-pb" aria-hidden="true">' + [["done", n.done], ["in_progress", n.in_progress], ["planned", n.planned], ["informational", n.other]]
      .map(([k, v]) => '<i style="width:' + v / t * 100 + '%;background:' + hue(k) + '"></i>').join("") + "</div>";
  }
  function badges(ch){
    const q = chQ(ch), s = chS(ch);
    return (q ? '<span class="tl-bd q" title="Open questions">? ' + q + "</span>" : "") + (s ? '<span class="tl-bd s" title="Slices with a security stake">' + SHIELD + s + "</span>" : "");
  }

  /* ---- layout ---- */
  const HDR = () => 122;
  const lanes = () => S.st === 1 ? [] : S.iso && S.actor ? [S.actor] : S.l === "none" ? [] : S.l === "team" ? [...new Set(D.chapters.flatMap(ch => ch.slices.map(id => D.info[id].team)))] : D.actors;
  const laneOf = i => S.iso && S.actor ? i.actor : S.l === "team" ? i.team : i.actor;
  function computeLayout(){
    const L = lanes(), rw = L.length ? (innerWidth < 700 ? 92 : 132) : 0, vw = sc.clientWidth || 1200, vh = sc.clientHeight || 600;
    const nL = Math.max(1, L.length), gap = S.st === 1 ? 10 : 24, pos = {};
    let x = 0;
    const nch = D.chapters.length, avail = vw - rw - gap * (D.groups.length - 1) - 2, chw1 = Math.max(176, avail / Math.max(1, nch));
    let row, th;
    if(S.st === 1){ row = 0; th = 0; }
    else { row = ROWH[S.st]; th = TILE[S.st].h; }
    const groups = [];
    D.groups.forEach(g => {
      const gx = x;
      g.chapters.forEach(id => {
        const ch = D.byId.get(id); if(!ch) return;
        const w = S.st === 1 ? chw1 : Math.max(ch.slices.length, S.st === 2 ? 4 : 3) * CW[S.st];
        pos[id] = {x, w, n:ch.slices.length}; x += w;
      });
      groups.push({...g, x:gx, w:x - gx}); x += gap;
    });
    return {L, rw, W:Math.max(1, x - gap), H:S.st === 1 ? 0 : nL * row + 10, row, th, pos, groups};
  }
  function tileBox(ch, i, r){
    const p = LY.pos[ch.id], top = r * LY.row + (LY.row - LY.th) / 2;
    if(S.st === 1){ const step = (p.w - 8) / Math.max(1, p.n); return {left:p.x + 4 + i * step, top, w:Math.max(2, step - 1.5), h:LY.th}; }
    return {left:p.x + (CW[S.st] - TILE[S.st].w) / 2 + i * CW[S.st], top, w:TILE[S.st].w, h:TILE[S.st].h};
  }
  const chDim = ch => (S.f === "questions" && !chQ(ch)) || (S.f === "security" && !chS(ch)) || (S.actor && !ch.slices.some(id => D.info[id].actor === S.actor));
  const sum = chs => { const r = {n:0, done:0, in_progress:0, planned:0, other:0, q:0, s:0}; chs.forEach(c => { const k = counts(c); r.n += c.slices.length; r.done += k.done; r.in_progress += k.in_progress; r.planned += k.planned; r.other += k.other; r.q += chQ(c); r.s += chS(c); }); return r; };
  const bar = (r, cls) => { const t = Math.max(1, r.n); return '<div class="' + (cls || "tl-pb") + '" aria-hidden="true">' + [["done", r.done], ["in_progress", r.in_progress], ["planned", r.planned], ["informational", r.other]].map(([k, v]) => '<i style="width:' + v / t * 100 + '%;background:' + hue(k) + '"></i>').join("") + "</div>"; };
  const mk = r => (r.q ? '<span class="tl-bd q" title="Open questions">? ' + r.q + "</span>" : "") + (r.s ? '<span class="tl-bd s" title="Slices with a security stake">' + SHIELD + r.s + "</span>" : "");
  // Overview: the steps of the story as panels, the chapters of each as rows. It fits the screen: no sideways scrolling.
  function buildOverview(){
    sc.className = "tl-sc tl-st1";
    sheet.style.width = "";
    frame.style.flex = ""; frame.style.height = "";
    const panels = D.groups.map(g => {
      const chs = g.chapters.map(id => D.byId.get(id)).filter(Boolean); if(!chs.length) return "";
      const a = sum(chs);
      return '<section class="tl-pn" style="grid-column:span ' + Math.max(2, Math.min(5, chs.length + 1)) + '"><header><div class="tl-pt">' + E.esc(g.title) + '</div><div class="tl-ps">' + E.esc(g.subtitle || "") + "</div></header>" +
        (g.summary ? '<p class="tl-sum">' + E.esc(g.summary) + "</p>" : "") + bar(a, "tl-pb big") +
        '<div class="tl-pst">' + a.n + " slices · " + a.done + " done · " + a.in_progress + " in progress · " + a.planned + " planned</div>" +
        '<div class="tl-bds">' + mk(a) + "</div>" +
        '<ol class="tl-rows">' + chs.map(c => '<li><button class="tl-row' + (S.selCh === c.id ? " on" : "") + (chDim(c) ? " dim" : "") + '" data-ch="' + E.esc(c.id) + '"><span class="n">' + (c.ui ? "" : c.n) + '</span><span class="b"><span class="t">' + E.esc(c.title) + "</span>" + bar(sum([c]), "tl-pb mini") + "</span><span class=\"m\">" + mk(sum([c])) + "</span></button></li>").join("") + "</ol></section>";
    }).join("");
    sheet.innerHTML = '<div class="tl-ov" style="grid-template-columns:repeat(' + D.groups.reduce((a, g) => a + Math.max(2, Math.min(5, g.chapters.length + 1)), 0) + ',minmax(0,1fr))">' + panels + "</div>";
  }
  function build(){
    LY = computeLayout();
    if(S.st === 1){ buildOverview(); return; }
    frame.style.flex = ""; frame.style.height = "";
    const {L, rw, W, H, row} = LY;
    sc.className = "tl-sc tl-st" + S.st;
    let h = "";
    L.forEach((l, r) => { if(r % 2) h += '<div class="tl-band" style="top:' + r * row + "px;height:" + row + 'px"></div>'; });
    LY.groups.forEach(g => { h += '<div class="tl-vl pr" style="left:' + g.x + 'px"></div>'; });
    D.chapters.forEach(ch => {
      const p = LY.pos[ch.id]; if(!p) return;
      if(S.st === 1) return;
      h += '<div class="tl-vl" style="left:' + p.x + 'px"></div>';
      ch.slices.forEach((id, i) => {
        const inf = D.info[id]; let r = 0;
        if(L.length){ r = L.indexOf(laneOf(inf)); if(r < 0) return; }
        const b = tileBox(ch, i, r), q = inf.questions.length, sec = secOn(inf);
        h += '<button class="tl-t ' + inf.type + (inf.external ? " x" : "") + (dimmed(inf) ? " dim" : "") + (S.sel === id ? " sel" : "") + (q ? " hq" : "") + (sec ? " hs" : "") +
          '" data-s="' + E.esc(id) + '" aria-label="' + E.esc(inf.slice.title) + '" style="left:' + b.left + "px;top:" + b.top + "px;width:" + b.w + "px;height:" + b.h + 'px">' +
          '<span class="sd" style="--sc:' + hue(inf.status) + '"></span><span class="lb">' + E.esc(inf.slice.title) + '</span><span class="mt">' + E.esc(inf.cmd || inf.evt) + "</span>" +
          (q ? '<i class="q" title="' + q + ' open question' + (q > 1 ? "s" : "") + '">?</i>' : "") + (sec ? '<i class="s" title="Security stake">' + SHIELD + "</i>" : "") + "</button>";
      });
    });
    const hh = HDR(), card = S.st === 1;

    const hdr = '<div class="tl-hdr" style="height:' + hh + "px;width:" + (rw + W) + 'px">' + (rw ? '<div class="tl-corner" style="height:' + (hh - 1) + "px;width:" + rw + 'px">' + (S.l === "team" ? "Team" : "Actor") + "</div>" : "") +
      LY.groups.map(g => '<div class="tl-p" style="left:' + (rw + g.x) + "px;width:" + g.w + 'px">' + E.esc(g.title) + "<span>" + E.esc(g.subtitle || "") + "</span></div>").join("") +
      D.chapters.map(ch => { const p = LY.pos[ch.id]; if(!p) return "";
        return '<button class="tl-c' + (p.w < 110 ? " nar" : "") + (p.w >= 260 ? " wide" : "") + (card && chDim(ch) ? " dim" : "") + '" data-ch="' + E.esc(ch.id) + '" style="left:' + (rw + p.x) + "px;width:" + p.w + "px;height:" + (hh - 23) + 'px"><div class="tl-cn">' +
          (ch.ui ? "" : "CH " + ch.n) + '</div><div class="tl-ct">' + E.esc(ch.title) + "</div>" + (card ? '<div class="tl-ux">' + E.esc(ch.ux) + '</div><div class="tl-stat">' + E.esc(chStat(ch)) + "</div>" : "") + pbar(ch) + '<div class="tl-bds">' + badges(ch) + "</div>" + (card ? '<div class="tl-end">' + (ch.end ? "<b>At the end:</b> " + E.esc(ch.end) : "") + "</div>" : '<div class="tl-ux">' + E.esc(ch.ux) + "</div>") + "</button>"; }).join("") + "</div>";
    const rail = rw ? '<div class="tl-rail" style="width:' + rw + "px;height:" + H + 'px">' + L.map((l, i) => '<button data-lane="' + E.esc(l) + '" aria-pressed="' + (S.l === "actor" && l === S.actor) + '" title="' + E.esc(l) + '" style="top:' + i * row + "px;height:" + row + "px;" + (row < 18 ? "font-size:10px" : "") + '">' + E.esc(l) + "</button>").join("") + "</div>" : "";
    sheet.style.width = (rw + W) + "px";
    sheet.innerHTML = hdr + (card ? "" : '<div class="tl-body" style="height:' + H + 'px">' + rail + '<div class="tl-plane" style="left:' + rw + "px;width:" + W + "px;height:" + H + 'px">' + h + "</div></div>");
  }
  function anchorAt(cx){ if(!LY) return null; const px = sc.scrollLeft + cx - LY.rw; for(const ch of D.chapters){ const p = LY.pos[ch.id]; if(p && px >= p.x && px < p.x + p.w) return {id:ch.id, f:(px - p.x) / p.w}; } return {id:D.chapters[0].id, f:0}; }
  function restore(a, cx){ if(!a) return; const p = LY.pos[a.id]; if(p) sc.scrollLeft = p.x + a.f * p.w + LY.rw - cx; }
  function rebuild(cx){ const c = cx == null ? sc.clientWidth / 2 : cx, a = anchorAt(c); build(); restore(a, c); }

  /* ---- toolbar and legend ---- */
  function chrome(){
    const c = D.cfg, pr = c.presets;
    const seg = (id, label, items, cur) => '<div class="tl-grp"><span class="tl-lbl">' + label + '</span><div class="tl-seg" id="' + id + '" role="group" aria-label="' + label + '">' +
      items.map(([v, t]) => '<button data-v="' + v + '" aria-pressed="' + (String(cur) === String(v)) + '">' + t + "</button>").join("") + "</div></div>";
    host.querySelector(".tl-bar").innerHTML =
      (pr && pr.length ? seg("tl-presets", "Audience", pr.map((p, i) => [i, E.esc(p.name)]), S.preset) : "") +
      '<div class="tl-grp"><span class="tl-lbl">Actor</span><select id="tl-actor" aria-label="Go to an actor"><option value="">All actors</option>' + D.actors.map(a => "<option" + (a === S.actor ? " selected" : "") + ">" + E.esc(a) + "</option>").join("") + '</select><button class="tl-tg" id="tl-iso" aria-pressed="' + S.iso + '"' + (S.actor ? "" : " disabled") + ">Only this actor</button></div>" +
      (S.st === 1 ? "" : seg("tl-lanes", "Lanes", [["actor", "Actor"], ["team", "Team"], ["none", "None"]], S.l)) +
      seg("tl-focus", "Focus", [["", "All"], ["questions", "Questions"], ["security", "Security"]], S.f) +
      seg("tl-zoom", "Zoom", [["out", "−"], [1, "Overview"], [2, "Slices"], [3, "Detail"], ["in", "+"]], S.st);
    const sw = (f, l, r) => '<span><i class="sw" style="background:' + f + ";border:1.5px solid " + l + ";" + (r || "") + '"></i>';
    host.querySelector(".tl-legend").innerHTML = sw("linear-gradient(var(--command-fill) 50%,var(--event-fill) 50%)", "var(--command-line)") + "Command, then event</span>" +
      sw("var(--proc-fill)", "var(--proc-line)", "border-radius:99px") + "Automation</span>" + sw("var(--read-fill)", "var(--read-line)") + "Read model</span>" +
      sw("var(--external-event-fill)", "var(--external-event-line)") + "External system</span>" +
      ["done", "in_progress", "planned"].map(k => '<span class="status" style="--sc:' + hue(k) + '"><span class="sd"></span>' + E.esc(E.STATUS_LABEL[k] || k) + "</span>").join("") +
      '<span><b class="tl-mk" style="background:var(--hot-fill);border:1.5px solid var(--hot-line);color:var(--hot-ink)">?</b>Open question (' + D.tot.q + ')</span><span><b class="tl-mk" style="background:var(--ink)">' + SHIELD.replace("<svg", '<svg style="width:8px;height:8px;fill:var(--panel)"') + "</b>Security stake (" + D.tot.s + ")</span>";
  }

  /* ---- selection bar ---- */
  function summary(){
    if(S.sel){
      const i = D.info[S.sel], s = i.slice;
      info.innerHTML = '<h3>' + E.esc(s.title) + '</h3><div class="row"><span class="status" style="--sc:' + hue(i.status) + '"><span class="sd"></span>' + E.esc(E.STATUS_LABEL[i.status] || i.status) + '</span>' +
        '<span class="pill">' + E.esc(E.PATTERN_LABEL[s.type] || s.type) + '</span><button class="tl-link" data-actor="' + E.esc(i.actor) + '">' + E.esc(i.actor) + '</button>' + (i.actorId ? '<a class="tl-link" href="#actor/' + encodeURIComponent(i.actorId) + '" title="The journey of this actor">journey</a>' : '') + '<span class="pill">' + E.esc(i.team) + "</span></div>" +
        i.questions.map(h => '<div class="hotq"><b>Open question</b> · ' + E.esc(h.question) + "</div>").join("") +
        (secOn(i) ? '<div class="sec"><b>Security</b> · ' + i.security.map(E.esc).join(", ") + "</div>" : "") +
        '<div class="btns"><button class="tl-primary" data-board="' + E.esc(S.sel) + '" title="Enter">Open on the board</button><button data-slide="' + E.esc(S.sel) + '">Slide</button><button data-open="' + E.esc(S.sel) + '">Scenarios</button><span class="muted tl-keys">← → next slice · Enter board · Esc</span></div>';
    } else if(S.selCh){
      const ch = D.byId.get(S.selCh);
      info.innerHTML = '<h3>' + (ch.ui ? "" : ch.n + ". ") + E.esc(ch.title) + "</h3>" + pbar(ch) + '<div class="row muted">' + ch.slices.length + " slices</div>" + (ch.ux ? "<div>" + E.esc(ch.ux) + "</div>" : "") +
        (ch.end ? '<div class="muted"><b>At the end:</b> ' + E.esc(ch.end) + "</div>" : "") + '<div class="btns"><button class="tl-primary" data-chboard="' + E.esc(ch.id) + '">Open the chapter</button><button data-zoomto="' + E.esc(ch.id) + '">Read its slices here</button></div>';
    } else info.innerHTML = '<span class="muted">Click a tile for its questions and security stake, a chapter header for what the client gets. Double-click a tile, or press Enter, to open it on the board.</span>';
  }

  /* ---- zoom and moves ---- */
  function setStop(n, cx){ n = Math.max(1, Math.min(3, n)); if(n === S.st) return; const was = S.st; S.st = n; chrome(); rebuild(cx); if(was === 1 && S.selCh) scrollToChapter(S.selCh, false); }
  function scrollToChapter(id, smooth){ const p = LY.pos[id]; if(p) sc.scrollTo({left:Math.max(0, p.x), behavior:smooth ? "smooth" : "auto"}); }
  function reveal(id){
    if(S.st === 1){ S.st = 2; chrome(); build(); }
    const ch = D.chapters.find(c => c.slices.includes(id)); if(!ch) return;
    const i = ch.slices.indexOf(id), inf = D.info[id], r = LY.L.length ? Math.max(0, LY.L.indexOf(laneOf(inf))) : 0, b = tileBox(ch, i, r);
    sc.scrollTo({left:Math.max(0, b.left + b.w / 2 + LY.rw - sc.clientWidth / 2), top:Math.max(0, b.top + b.h / 2 - (sc.clientHeight - HDR()) / 2), behavior:"smooth"});
  }
  function setActor(a, go){
    S.actor = a; if(!a) S.iso = false; if(a && S.l !== "actor") S.l = "actor";
    chrome(); rebuild();
    if(go && a){ const first = D.chapters.flatMap(c => c.slices).find(id => D.info[id].actor === a); if(first) reveal(first); }
  }
  function applyPreset(i){
    const p = D.cfg.presets[i]; if(!p) return;
    S.preset = i; S.st = p.zoom || 2; S.l = p.lanes || "actor"; S.f = p.focus || ""; S.actor = ""; S.iso = false; S.sel = null; S.selCh = null;
    chrome(); build(); sc.scrollLeft = 0; sc.scrollTop = 0; summary();
  }
  function select(id){ S.sel = id; S.selCh = null; sc.querySelectorAll(".tl-t").forEach(t => t.classList.toggle("sel", t.dataset.s === id)); summary(); persist(); }

  /* ---- state that survives a trip to the board (the page reloads when a chapter opens) ---- */
  const KEY = () => "emc-timeline:" + (M.title || "");
  function persist(){
    try{ sessionStorage.setItem(KEY(), JSON.stringify({st:S.st, l:S.l, f:S.f, actor:S.actor, iso:S.iso, sel:S.sel, selCh:S.selCh, preset:S.preset, sl:sc ? sc.scrollLeft : 0, stp:sc ? sc.scrollTop : 0})); }catch(_){}
  }
  function restoreState(){
    try{
      const j = JSON.parse(sessionStorage.getItem(KEY()) || "null"); if(!j) return null;
      ["st", "l", "f", "actor", "iso", "preset"].forEach(k => { if(j[k] !== undefined) S[k] = j[k]; });
      S.sel = j.sel && D.info[j.sel] ? j.sel : null; S.selCh = j.selCh && D.byId.has(j.selCh) ? j.selCh : null;
      return j;
    }catch(_){ return null; }
  }
  const chapterOf = id => D.chapters.find(c => c.slices.includes(id));
  // Keep the selected tile in view, and scroll only when it is not: a step with the arrow keys must not recenter the page.
  function ensureVisible(id){
    const ch = chapterOf(id); if(!ch) return;
    const i = ch.slices.indexOf(id), inf = D.info[id], r = LY.L.length ? Math.max(0, LY.L.indexOf(laneOf(inf))) : 0, b = tileBox(ch, i, r);
    const l = b.left + LY.rw, t = b.top + HDR(), mx = 48;
    const x = l - mx < sc.scrollLeft + LY.rw ? l - mx - LY.rw : l + b.w + mx > sc.scrollLeft + sc.clientWidth ? l + b.w + mx - sc.clientWidth : sc.scrollLeft;
    const y = t - mx < sc.scrollTop + HDR() ? t - mx - HDR() : t + b.h + mx > sc.scrollTop + sc.clientHeight ? t + b.h + mx - sc.clientHeight : sc.scrollTop;
    if(x !== sc.scrollLeft || y !== sc.scrollTop) sc.scrollTo({left:Math.max(0, x), top:Math.max(0, y), behavior:"smooth"});
  }
  // To the board, centered on the slice at 100%; the browser Back button returns here, with the same view.
  function openBoard(id){
    const ch = chapterOf(id); if(!ch) return;
    persist();
    try{ sessionStorage.setItem("emc-focus", JSON.stringify({slice:id})); sessionStorage.setItem("emc-from-timeline", "1"); }catch(_){}
    location.hash = E.chapterHref(ch.id) + "/model";
  }
  function openSlide(id){
    const ch = chapterOf(id); if(!ch) return;
    persist();
    try{ sessionStorage.setItem("emc-from-timeline", "1"); }catch(_){}
    location.hash = E.chapterHref(ch.id) + "/slides/" + (ch.slices.indexOf(id) + 1);
  }
  function openChapterBoard(chId){
    persist();
    try{ sessionStorage.setItem("emc-from-timeline", "1"); }catch(_){}
    location.hash = E.chapterHref(chId) + "/model";
  }
  function step(delta){
    if(!S.sel) return;
    const flat = D.chapters.flatMap(c => c.slices), i = flat.indexOf(S.sel) + delta;
    if(i < 0 || i >= flat.length) return;
    select(flat[i]); ensureVisible(flat[i]);
  }

  /* ---- events ---- */
  function wire(){
    let moved = false, drag = null, acc = 0, last = 0;
    sc.addEventListener("mousedown", e => { if(e.button === 0 && !(e.target.closest && e.target.closest("select,input,textarea"))) e.preventDefault(); });
    sc.addEventListener("pointerdown", e => { if(e.pointerType !== "mouse" || e.button !== 0) return; drag = {x:e.clientX, y:e.clientY, l:sc.scrollLeft, t:sc.scrollTop}; moved = false; });
    window.addEventListener("pointermove", e => { if(!drag) return; const dx = e.clientX - drag.x, dy = e.clientY - drag.y; if(!moved && Math.hypot(dx, dy) < 5) return; moved = true; sc.classList.add("pan"); sc.scrollLeft = drag.l - dx; sc.scrollTop = drag.t - dy; });
    window.addEventListener("pointerup", () => { drag = null; sc.classList.remove("pan"); });
    sc.addEventListener("click", e => { if(moved){ e.stopPropagation(); e.preventDefault(); moved = false; } }, true);
    sc.addEventListener("wheel", e => {
      if(e.ctrlKey || e.metaKey){ e.preventDefault(); acc += e.deltaY; const now = Date.now(); if(Math.abs(acc) > 30 && now - last > 220){ setStop(S.st + (acc < 0 ? 1 : -1), e.clientX - sc.getBoundingClientRect().left); acc = 0; last = now; } return; }
      if(sc.scrollHeight <= sc.clientHeight + 2 && Math.abs(e.deltaY) > Math.abs(e.deltaX)){ e.preventDefault(); sc.scrollLeft += e.deltaY; }
    }, {passive:false});
    host.addEventListener("click", e => {
      const b = e.target.closest("button, a"); if(!b) return;
      if(b.dataset.s){ select(b.dataset.s); return; }
      if(b.dataset.ch){ S.sel = null; S.selCh = b.dataset.ch; sc.querySelectorAll(".tl-t.sel").forEach(t => t.classList.remove("sel")); sc.querySelectorAll(".tl-row").forEach(r => r.classList.toggle("on", r.dataset.ch === b.dataset.ch)); summary(); persist(); return; }
      if(b.dataset.lane !== undefined){ setActor(S.actor === b.dataset.lane ? "" : b.dataset.lane, false); return; }
      if(b.dataset.actor){ setActor(b.dataset.actor, true); return; }
      if(b.dataset.open){ E.openSliceDetail(D.info[b.dataset.open].slice, "timeline"); return; }
      if(b.dataset.board){ openBoard(b.dataset.board); return; }
      if(b.dataset.slide){ openSlide(b.dataset.slide); return; }
      if(b.dataset.chboard){ openChapterBoard(b.dataset.chboard); return; }
      if(b.dataset.zoomto){ if(S.st < 3){ S.st = 3; chrome(); build(); } scrollToChapter(b.dataset.zoomto, true); return; }
      if(b.id === "tl-iso"){ S.iso = !S.iso; chrome(); build(); return; }
      const g = b.closest(".tl-seg"); if(!g || b.dataset.v === undefined) return;
      const v = b.dataset.v;
      if(g.id === "tl-presets") applyPreset(+v);
      else if(g.id === "tl-lanes"){ S.l = v; S.iso = false; chrome(); rebuild(); }
      else if(g.id === "tl-focus"){ S.f = v; chrome(); build(); }
      else if(g.id === "tl-zoom"){ if(v === "in") setStop(S.st + 1); else if(v === "out") setStop(S.st - 1); else setStop(+v); }
    });
    host.addEventListener("change", e => { if(e.target.id === "tl-actor") setActor(e.target.value, true); });
    sc.addEventListener("dblclick", e => {
      const t = e.target.closest(".tl-t"); if(t){ openBoard(t.dataset.s); return; }
      const row = e.target.closest(".tl-row"); if(row){ S.selCh = row.dataset.ch; S.sel = null; S.st = 2; chrome(); build(); scrollToChapter(row.dataset.ch, false); persist(); return; }
      const h = e.target.closest(".tl-c"); if(h){ S.st = 3; chrome(); build(); scrollToChapter(h.dataset.ch, false); }
    });
    document.addEventListener("keydown", e => {
      const tg = e.target && e.target.closest ? e.target : null;
      if(document.body.dataset.view !== "timeline" || (tg && tg.matches("input,textarea,select"))) return;
      if(e.key === "1" || e.key === "2" || e.key === "3") setStop(+e.key);
      else if(e.key === "+" || e.key === "=") setStop(S.st + 1);
      else if(e.key === "-") setStop(S.st - 1);
      else if(e.key.toLowerCase() === "a"){ e.preventDefault(); host.querySelector("#tl-actor").focus(); }
      else if(e.key === "ArrowRight" && S.sel){ e.preventDefault(); step(1); }
      else if(e.key === "ArrowLeft" && S.sel){ e.preventDefault(); step(-1); }
      else if(e.key === "Enter" && S.sel && !(tg && tg.closest("button, a"))){ e.preventDefault(); openBoard(S.sel); }
      else if(e.key === "Escape" && (S.sel || S.selCh)){ S.sel = null; S.selCh = null; sc.querySelectorAll(".tl-t.sel").forEach(t => t.classList.remove("sel")); summary(); persist(); }
    });
    sc.addEventListener("mouseover", e => {
      const t = e.target.closest(".tl-t"), h = e.target.closest(".tl-c");
      if(t){ const i = D.info[t.dataset.s], q = i.questions.length; tip.innerHTML = E.esc(i.slice.title) + "<small>" + E.esc(i.actor) + " · " + E.esc(E.STATUS_LABEL[i.status] || i.status) + (q ? " · " + q + " open question" + (q > 1 ? "s" : "") : "") + (secOn(i) ? " · security" : "") + "</small>"; tip.style.display = "block"; return; }
      if(h){ const ch = D.byId.get(h.dataset.ch); tip.innerHTML = "<b>" + E.esc(ch.title) + "</b>" + (ch.ux ? "<small>" + E.esc(ch.ux) + "</small>" : "") + (ch.end ? "<small><b>At the end:</b> " + E.esc(ch.end) + "</small>" : ""); tip.style.display = "block"; return; }
      tip.style.display = "none";
    });
    sc.addEventListener("mouseleave", () => { tip.style.display = "none"; });
    document.addEventListener("mousemove", e => { if(tip.style.display === "block"){ tip.style.left = Math.min(e.clientX + 14, innerWidth - 340) + "px"; tip.style.top = Math.min(e.clientY + 14, innerHeight - 160) + "px"; } });
    window.addEventListener("resize", () => { if(built && document.body.dataset.view === "timeline") rebuild(); });
  }

  function init(){
    host = document.getElementById("board-timeline"); if(!host) return;
    D = prepare();
    host.innerHTML = '<div class="tl-bar"></div><div class="tl-legend"></div><div class="tl-frame"><div class="tl-sc" tabindex="0" aria-label="Timeline. Scroll or drag to move."><div class="tl-sheet"></div></div></div><div class="tl-info"></div><div class="tl-tip"></div>';
    frame = host.querySelector(".tl-frame"); sc = host.querySelector(".tl-sc"); sheet = host.querySelector(".tl-sheet"); info = host.querySelector(".tl-info"); tip = host.querySelector(".tl-tip");
    if(D.cfg.presets && D.cfg.presets.length){ const p = D.cfg.presets[0]; S.preset = 0; S.st = p.zoom || 2; S.l = p.lanes || "actor"; S.f = p.focus || ""; }
    const saved = restoreState();
    wire(); built = true;
    let raf = 0; sc.addEventListener("scroll", () => { if(document.body.dataset.view === "timeline"){ S.lastL = sc.scrollLeft; S.lastT = sc.scrollTop; } cancelAnimationFrame(raf); raf = requestAnimationFrame(persist); }, {passive:true});
    chrome(); build(); summary();
    if(saved){ sc.scrollLeft = saved.sl || 0; sc.scrollTop = saved.stp || 0; }
    arrive();
  }
  // Back from the board: select the slice that was open there, and keep the scroll the page had.
  function arrive(){
    let last = null;
    try{ last = sessionStorage.getItem("emc-last-slice"); sessionStorage.removeItem("emc-last-slice"); sessionStorage.removeItem("emc-from-timeline"); }catch(_){}
    let handed = null;
    try{ handed = sessionStorage.getItem("emc-timeline-actor"); sessionStorage.removeItem("emc-timeline-actor"); }catch(_){}
    if(handed && D.actors.includes(handed)){ setActor(handed, true); }
    if(last && D.info[last] && last !== S.sel){ if(S.st === 1){ S.st = 2; chrome(); build(); } select(last); ensureVisible(last); }
  }
  // The derived facts of every slice, shared with the actors page.
  E.timelineData = () => D || (D = prepare());
  window.renderTimeline = function(){
    if(!built){ init(); return; }
    const l = sc.scrollLeft, t = sc.scrollTop, back = {l:S.lastL, t:S.lastT};
    rebuild();
    sc.scrollLeft = back.l != null ? back.l : l; sc.scrollTop = back.t != null ? back.t : t;
    arrive();
  };
  window.EMC_TIMELINE_STATE = S;
})();
