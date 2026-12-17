/* --------------------------- Actors page --------------------------- */
/* #actors is a plain home: one card per actor, by side (client, Ledger, Thales), then the actor groups.
   A card shows who the actor is, how many slices it takes part in, and in which chapters. #actor/<id> is
   the journey of one actor or group: every slice it takes part in, in story order, grouped by chapter,
   with its status, its open questions and its security stake, then its rights, limits and risks. It reads
   the same facts as the timeline page (EMC.timelineData). The slices that no element gives an actor to
   form one more entry, "System steps". */
(function(){
  const E = window.EMC;
  if(!E) return;
  const M = E.FULL_MODEL;
  const NONE = "__none";
  const SHIELD = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 0 1.5 2.6v4.7c0 4 2.7 7 6.5 8.7 3.8-1.7 6.5-4.7 6.5-8.7V2.6z"/></svg>';
  const KNOWN_SIDES = ["client", "ledger", "thales"];
  const cap = s => s.charAt(0).toUpperCase() + s.slice(1);
  let host, T, built = false, selected = null, query = "", openRow = null, shared = new Set();

  const actorOf = info => info.actorId || NONE;
  const title = id => id === NONE ? "System steps" : (((M.actors || {})[id] || {}).title || id);
  const hue = s => E.statusVar(s || "created");
  const groups = () => M.actorGroups || [];
  const groupById = id => groups().find(g => g.id === id);
  const sideOf = id => { const t = ((M.actors || {})[id] || {}).tags || []; const s = t.find(x => x.startsWith("side:")); return s ? s.slice(5) : ""; };

  function order(){
    const seen = [];
    T.chapters.forEach(ch => ch.slices.forEach(id => { const a = actorOf(T.info[id]); if(!seen.includes(a)) seen.push(a); }));
    Object.keys(M.actors || {}).sort().forEach(a => { if(!seen.includes(a)) seen.push(a); });
    return seen.filter(a => a !== NONE).concat(seen.includes(NONE) ? [NONE] : []);
  }
  function journey(ids){
    const set = new Set(ids);
    return T.chapters.map(ch => ({ch, slices:ch.slices.filter(id => set.has(id))})).filter(g => g.slices.length);
  }
  const alsoOf = a => new Set(((M.actors || {})[a] || {}).alsoActsIn || []);
  const idsOfActor = a => { const also = alsoOf(a); return T.chapters.flatMap(ch => ch.slices).filter(id => actorOf(T.info[id]) === a || also.has(id)); };
  const idsOfGroup = g => {
    const members = new Set((g.members || []).map(m => m.actor));
    const wf = new Set(g.workflows || []);
    return T.chapters.flatMap(ch => ch.slices).filter(id => members.has(actorOf(T.info[id])) || wf.has(id));
  };
  const chapterOfSlice = id => T.chapters.find(c => c.slices.includes(id));
  const stats = ids => ({slices:ids.length, chapters:new Set(ids.map(id => chapterOfSlice(id).id)).size,
    q:ids.reduce((a, id) => a + T.info[id].questions.length, 0), s:ids.filter(id => T.info[id].security.length).length});
  const marks = (q, s) => (q ? '<span class="ac-bd q" title="Open questions">? ' + q + "</span>" : "") + (s ? '<span class="ac-bd s" title="Security stake">' + SHIELD + s + "</span>" : "");
  const list = items => items && items.length ? "<ul>" + items.map(t => "<li>" + E.esc(t) + "</li>").join("") + "</ul>" : "";
  const actorLink = id => '<a class="ac-ref" href="#actor/' + encodeURIComponent(id) + '">' + E.esc(title(id)) + "</a>";
  const firstSentence = t => { const s = String(t || "").trim(); const m = s.match(/^.*?[.!?](?:\s|$)/); return (m ? m[0] : s).trim(); };
  // One cell for each chapter: filled where the actor has a slice. It says in one look where the actor is needed.
  function strip(ids){
    const inCh = new Set(ids.map(id => chapterOfSlice(id).id));
    return '<span class="ac-strip" aria-hidden="true">' + T.chapters.map(c => '<i class="' + (inCh.has(c.id) ? "on" : "") + '" title="' + E.esc((c.ui ? "" : c.n + ". ") + c.title) + '"></i>').join("") + "</span>";
  }

  /* ---- home ---- */
  function card(id, ids, label, note, href){
    const st = stats(ids);
    return '<a class="ac-card" href="' + href + '"><span class="ac-ct">' + E.esc(label) + "</span>" + (note ? '<span class="ac-cd">' + E.esc(note) + "</span>" : "") +
      '<span class="ac-cs"><b>' + st.slices + "</b> slice" + (st.slices === 1 ? "" : "s") + " · <b>" + st.chapters + "</b> chapter" + (st.chapters === 1 ? "" : "s") + "</span>" + strip(ids) + '<span class="ac-cm">' + marks(st.q, st.s) + "</span></a>";
  }
  function home(){
    const q = query.trim().toLowerCase(), ok = t => !q || String(t).toLowerCase().includes(q);
    const all = order().filter(a => ok(title(a)) || ok(((M.actors || {})[a] || {}).description));
    const sides = [...new Set(order().map(sideOf).filter(Boolean))].sort((a, b) => { const i = KNOWN_SIDES.indexOf(a), j = KNOWN_SIDES.indexOf(b); return (i < 0 ? 99 : i) - (j < 0 ? 99 : j); });
    const sections = sides.map(k => [cap(k), all.filter(a => a !== NONE && sideOf(a) === k)])
      .concat([[sides.length ? "Other" : "Actors", all.filter(a => a === NONE || !sideOf(a))]]).filter(([, l]) => l.length);
    const gs = groups().filter(g => ok(g.title) || (g.members || []).some(m => ok(title(m.actor))));
    return '<header class="ac-home"><h1>Who does what</h1><p class="ac-intro">' + order().filter(a => a !== NONE).length + (order().filter(a => a !== NONE).length === 1 ? " actor" : " actors") + (groups().length ? " and " + groups().length + (groups().length === 1 ? " group" : " groups") : "") + ". Pick one to follow its journey, slice by slice, in story order.</p>" + (T.cfg && T.cfg.intro ? '<p class="ac-intro ac-lead">' + E.esc(T.cfg.intro) + "</p>" : "") +
      '<input class="ac-search" type="search" placeholder="Find an actor" aria-label="Find an actor" value="' + E.esc(query) + '"></header>' +
      sections.map(([label, ids]) => '<section class="ac-sec"><h2>' + label + '</h2><div class="ac-grid">' + ids.map(a => card(a, idsOfActor(a), title(a), a === NONE ? "Automations and system facts: no screen gives them to an actor." : firstSentence(((M.actors || {})[a] || {}).description), "#actor/" + encodeURIComponent(a))).join("") + "</div></section>").join("") +
      (gs.length ? '<section class="ac-sec"><h2>Groups</h2><p class="ac-note">Pairs and quorums: people who act together, or who must be different people.</p><div class="ac-grid">' + gs.map(g => card(g.id, idsOfGroup(g), g.title, (g.members || []).map(m => title(m.actor) + (m.count ? " (" + m.count + ")" : "")).join(", "), "#actor/" + encodeURIComponent(g.id))).join("") + "</div></section>" : "") +
      (all.length || gs.length ? "" : '<p class="ac-note">No match.</p>');
  }

  /* ---- one actor ---- */
  function rights(src){
    const col = (label, items) => items && items.length ? "<div><h3>" + label + "</h3>" + list(items) + "</div>" : "";
    const grid = col("Rights", src.rights) + col("Cannot", src.cannot);
    return (grid ? '<div class="ac-cols">' + grid + "</div>" : "") + (src.risks && src.risks.length ? "<h3>Risks</h3><ul>" + src.risks.map(r => "<li>" + E.esc(r.text) + (r.workflow && T.info[r.workflow] ? ' <button class="ac-lk" data-slice="' + E.esc(r.workflow) + '">' + E.esc(T.info[r.workflow].slice.title) + "</button>" : "") + "</li>").join("") + "</ul>" : "");
  }
  function row(id){
    const i = T.info[id], s = i.slice, open = openRow === id;
    const ch = chapterOfSlice(id), n = ch.slices.indexOf(id) + 1;
    let h = '<li class="ac-row' + (open ? " open" : "") + '"><button class="ac-rt" data-row="' + E.esc(id) + '"><span class="sd" style="--sc:' + hue(i.status) + '"></span><span class="t">' + E.esc(s.title) + (shared.has(id) ? ' <span class="ac-note">shared slice</span>' : "") + '</span><span class="ac-note">' + E.esc(i.team) + "</span>" + marks(i.questions.length, i.security.length ? 1 : 0) + "</button>";
    if(open){
      h += '<div class="ac-det"><div class="ac-chips"><span class="status" style="--sc:' + hue(i.status) + '"><span class="sd"></span>' + E.esc(E.STATUS_LABEL[i.status] || i.status) + '</span><span class="ac-chip">' + E.esc(E.PATTERN_LABEL[s.type] || s.type) + "</span></div>" +
        (i.cmd ? '<p class="ac-note">Command <code>' + E.esc(i.cmd) + "</code>" + (i.evt ? ' → <code>' + E.esc(i.evt) + "</code>" : "") + "</p>" : i.evt ? '<p class="ac-note"><code>' + E.esc(i.evt) + "</code></p>" : "") +
        i.questions.map(q => '<div class="ac-q"><b>Open question</b> · ' + E.esc(q.question) + "</div>").join("") +
        (i.security.length ? '<div class="ac-s"><b>Security</b> · ' + i.security.map(E.esc).join(", ") + "</div>" : "") +
        '<div class="ac-acts"><button data-board="' + E.esc(id) + '" class="pri">Open on the board</button><button data-slide="' + E.esc(id) + '" data-n="' + n + '">Slide</button><button data-scen="' + E.esc(id) + '">Scenarios</button><button data-tl="' + E.esc(id) + '">On the timeline</button></div></div>';
    }
    return h + "</li>";
  }
  const nice = t => { const s = String(t).replace(/^side:/, "").replace(/-/g, " "); return /^side:/.test(t) ? cap(s) + " side" : cap(s); };
  const roleQuestions = id => (M.hotspots || []).filter(h => h.status !== "resolved" && (h.target === "actor." + id || h.target === "actor_group." + id));
  function detail(id){
    const g = groupById(id), a = (M.actors || {})[id];
    const ids = g ? idsOfGroup(g) : idsOfActor(id), st = stats(ids), j = journey(ids), rq = roleQuestions(id);
    shared = g ? new Set() : new Set(ids.filter(x => actorOf(T.info[x]) !== id));
    st.q += rq.length;
    const tagList = (g ? g.tags : a && a.tags) || [];
    const pick = '<select class="ac-pick" aria-label="Go to another actor">' + order().map(x => '<option value="' + E.esc(x) + '"' + (x === id ? " selected" : "") + ">" + E.esc(title(x)) + "</option>").join("") + "</select>";
    const intro = g ? (g.description ? "<p>" + E.esc(g.description) + "</p>" : "") + '<p class="ac-members"><b>Members</b> ' + (g.members || []).map(m => actorLink(m.actor) + (m.count ? ' <span class="ac-note">' + E.esc(m.count) + "</span>" : "")).join(" ") + "</p>"
      : id === NONE ? '<p class="ac-note">Automations and system facts: no screen gives them to an actor.</p>' : (a && a.description ? "<p>" + E.esc(a.description) + "</p>" : "") + (a && a.designatedBy ? '<p class="ac-note">Designated by ' + E.esc(a.designatedBy) + "</p>" : "");
    const src = g || a || {};
    const refs = !g && a ? ((a.mayAlsoBe && a.mayAlsoBe.length ? "<p><b>May also be</b> " + a.mayAlsoBe.map(actorLink).join(" ") + "</p>" : "") + (a.mustNotAlsoBe && a.mustNotAlsoBe.length ? "<p><b>Must not also be</b> " + a.mustNotAlsoBe.map(actorLink).join(" ") + "</p>" : "")) : "";
    const roleBody = rights(src) + refs + (rq.length ? "<h3>Open questions about this role</h3>" + rq.map(h => '<div class="ac-q"><b>Open question</b> · ' + E.esc(h.question) + "</div>").join("") : "");
    return '<nav class="ac-nav"><a href="#actors">← All actors</a>' + pick + "</nav>" +
      '<header class="ac-head"><h1>' + E.esc(g ? g.title : title(id)) + "</h1>" + '<div class="ac-chips">' + tagList.map(t => '<span class="ac-chip">' + E.esc(nice(t)) + "</span>").join("") + (g ? '<span class="ac-chip">group</span>' : "") + "</div>" + intro +
      '<p class="ac-stats"><b>' + st.slices + "</b> slices in <b>" + st.chapters + "</b> chapters" + (st.q ? ' · <span class="ac-bd q">? ' + st.q + " open</span>" : "") + (st.s ? ' · <span class="ac-bd s">' + SHIELD + st.s + " security</span>" : "") + "</p>" + strip(ids) +
      '<div class="ac-btns"><button data-tla="' + E.esc(id) + '"' + (g || id === NONE ? " disabled" : "") + '>Show on the timeline</button></div></header>' +
      '<section class="ac-journey"><h2>Journey</h2>' + (j.length ? j.map(c => '<div class="ac-chap"><h3><a href="' + E.chapterHref(c.ch.id) + '/model">' + (c.ch.ui ? "" : c.ch.n + ". ") + E.esc(c.ch.title) + '</a><span class="ac-note">' + c.slices.length + " of " + c.ch.slices.length + '</span></h3><ol>' + c.slices.map(row).join("") + "</ol></div>").join("") : '<p class="ac-note">No slice for this actor.</p>') + "</section>" +
      (roleBody ? '<details class="ac-role"' + (rq.length ? " open" : "") + "><summary>Rights, limits and risks</summary>" + roleBody + "</details>" : "");
  }
  function paint(){ host.querySelector(".ac-main").innerHTML = selected ? detail(selected) : home(); }

  /* ---- moves ---- */
  function toBoard(id){
    const ch = chapterOfSlice(id);
    try{ sessionStorage.setItem("emc-focus", JSON.stringify({slice:id})); }catch(_){}
    location.hash = E.chapterHref(ch.id) + "/model";
  }
  function toTimeline(actorTitle, sliceId){
    try{ if(actorTitle) sessionStorage.setItem("emc-timeline-actor", actorTitle); if(sliceId) sessionStorage.setItem("emc-last-slice", sliceId); }catch(_){}
    location.hash = "#timeline";
  }
  function init(){
    host = document.getElementById("board-actors"); if(!host) return;
    host.innerHTML = '<div class="ac-main"></div>';
    host.addEventListener("input", e => {
      if(!e.target.classList.contains("ac-search")) return;
      query = e.target.value; const pos = e.target.selectionStart;
      host.querySelector(".ac-main").innerHTML = home();
      const input = host.querySelector(".ac-search"); input.focus(); input.setSelectionRange(pos, pos);
    });
    host.addEventListener("change", e => { if(e.target.classList.contains("ac-pick")) location.hash = "#actor/" + encodeURIComponent(e.target.value); });
    host.addEventListener("click", e => {
      const b = e.target.closest("button"); if(!b) return;
      if(b.dataset.row){ openRow = openRow === b.dataset.row ? null : b.dataset.row; paint(); return; }
      if(b.dataset.board){ toBoard(b.dataset.board); return; }
      if(b.dataset.slide){ location.hash = E.chapterHref(chapterOfSlice(b.dataset.slide).id) + "/slides/" + b.dataset.n; return; }
      if(b.dataset.scen){ E.openSliceDetail(T.info[b.dataset.scen].slice, "actors"); return; }
      if(b.dataset.tl){ const i = T.info[b.dataset.tl]; toTimeline(i.actorId ? i.actor : "", b.dataset.tl); return; }
      if(b.dataset.tla){ toTimeline(title(b.dataset.tla), null); return; }
      if(b.dataset.slice){ toBoard(b.dataset.slice); }
    });
    built = true;
  }
  window.renderActors = function(actorId){
    if(!built){ T = E.timelineData(); init(); }
    const all = order();
    const wanted = actorId && (all.includes(actorId) || groupById(actorId)) ? actorId : null;
    if(wanted !== selected){ selected = wanted; openRow = null; }
    paint();
    const scroller = host.querySelector(".ac-main"); if(scroller) scroller.scrollTop = 0;
  };
})();
