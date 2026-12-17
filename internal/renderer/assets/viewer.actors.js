/* --------------------------- Actors page --------------------------- */
/* One actor at a time: the role (from the actor and actor group blocks of the model), then the
   journey: every slice the actor takes part in, in story order, grouped by chapter, with its status,
   its open questions and its security stake. Routes: #actors, #actor/<id>. It reads the same facts as
   the timeline page (EMC.timelineData). The slices that no element gives an actor to form one more
   entry, "System steps". */
(function(){
  const E = window.EMC;
  if(!E) return;
  const M = E.FULL_MODEL;
  const NONE = "__none";
  const SHIELD = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 0 1.5 2.6v4.7c0 4 2.7 7 6.5 8.7 3.8-1.7 6.5-4.7 6.5-8.7V2.6z"/></svg>';
  let host, T, built = false, selected = null, query = "", openRow = null;

  const actorOf = info => info.actorId || NONE;
  const title = id => id === NONE ? "System steps" : (((M.actors || {})[id] || {}).title || id);
  const hue = s => E.statusVar(s || "created");
  const groups = () => M.actorGroups || [];
  const groupById = id => groups().find(g => g.id === id);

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
  const idsOfActor = a => T.chapters.flatMap(ch => ch.slices).filter(id => actorOf(T.info[id]) === a);
  const idsOfGroup = g => {
    const members = new Set((g.members || []).map(m => m.actor));
    const wf = new Set((g.workflows || []));
    return T.chapters.flatMap(ch => ch.slices).filter(id => members.has(actorOf(T.info[id])) || wf.has(id));
  };
  const stats = ids => ({slices:ids.length, chapters:new Set(ids.map(id => T.chapters.find(c => c.slices.includes(id)).id)).size,
    q:ids.reduce((a, id) => a + T.info[id].questions.length, 0), s:ids.filter(id => T.info[id].security.length).length});
  const marks = (q, s) => (q ? '<span class="ac-bd q" title="Open questions">? ' + q + "</span>" : "") + (s ? '<span class="ac-bd s" title="Security stake">' + SHIELD + s + "</span>" : "");
  const list = items => items && items.length ? "<ul>" + items.map(t => "<li>" + E.esc(t) + "</li>").join("") + "</ul>" : "";
  const actorLink = id => '<a class="ac-ref" href="#actor/' + encodeURIComponent(id) + '">' + E.esc(title(id)) + "</a>";

  /* ---- sidebar ---- */
  function sidebar(){
    const q = query.trim().toLowerCase();
    const match = t => !q || t.toLowerCase().includes(q);
    const entry = (id, label, ids) => {
      const st = stats(ids);
      return '<li><a class="ac-item' + (selected === id ? " on" : "") + '" href="#actor/' + encodeURIComponent(id) + '"><span class="n">' + E.esc(label) + '</span><span class="c">' + st.slices + "</span>" + marks(st.q, st.s) + "</a></li>";
    };
    const gs = groups().filter(g => match(g.title)).map(g => entry(g.id, g.title, idsOfGroup(g)));
    const as = order().filter(a => match(title(a))).map(a => entry(a, title(a), idsOfActor(a)));
    return '<input class="ac-search" type="search" placeholder="Find an actor" aria-label="Find an actor" value="' + E.esc(query) + '">' +
      (gs.length ? '<h2>Groups</h2><ul>' + gs.join("") + "</ul>" : "") + '<h2>Actors</h2><ul>' + (as.join("") || '<li class="ac-none">No match</li>') + "</ul>";
  }

  /* ---- main ---- */
  function roleCard(id){
    const a = (M.actors || {})[id]; if(!a) return id === NONE ? '<p class="ac-note">Steps that no screen gives to an actor: automations and system facts.</p>' : "";
    const rows = [];
    if(a.description) rows.push("<p>" + E.esc(a.description) + "</p>");
    if(a.designatedBy) rows.push('<p class="ac-note">Designated by ' + E.esc(a.designatedBy) + "</p>");
    const col = (label, items) => items && items.length ? "<div><h3>" + label + "</h3>" + list(items) + "</div>" : "";
    const grid = col("Rights", a.rights) + col("Cannot", a.cannot);
    if(grid) rows.push('<div class="ac-cols">' + grid + "</div>");
    const refs = (label, ids) => ids && ids.length ? "<p><b>" + label + "</b> " + ids.map(actorLink).join(" ") + "</p>" : "";
    rows.push(refs("May also be", a.mayAlsoBe) + refs("Must not also be", a.mustNotAlsoBe));
    if(a.risks && a.risks.length) rows.push("<h3>Risks</h3><ul>" + a.risks.map(r => "<li>" + E.esc(r.text) + (r.workflow && T.info[r.workflow] ? ' <button class="ac-lk" data-slice="' + E.esc(r.workflow) + '">' + E.esc(T.info[r.workflow].slice.title) + "</button>" : "") + "</li>").join("") + "</ul>");
    return rows.join("");
  }
  function groupCard(g){
    const rows = [];
    if(g.description) rows.push("<p>" + E.esc(g.description) + "</p>");
    rows.push('<h3>Members</h3><ul class="ac-members">' + (g.members || []).map(m => "<li>" + actorLink(m.actor) + (m.count ? ' <span class="ac-note">' + E.esc(m.count) + "</span>" : "") + "</li>").join("") + "</ul>");
    const col = (label, items) => items && items.length ? "<div><h3>" + label + "</h3>" + list(items) + "</div>" : "";
    const grid = col("Rights", g.rights) + col("Cannot", g.cannot);
    if(grid) rows.push('<div class="ac-cols">' + grid + "</div>");
    if(g.risks && g.risks.length) rows.push("<h3>Risks</h3><ul>" + g.risks.map(r => "<li>" + E.esc(r.text) + "</li>").join("") + "</ul>");
    return rows.join("");
  }
  function row(id){
    const i = T.info[id], s = i.slice, open = openRow === id;
    const ch = T.chapters.find(c => c.slices.includes(id)), n = ch.slices.indexOf(id) + 1;
    let h = '<li class="ac-row' + (open ? " open" : "") + '"><button class="ac-rt" data-row="' + E.esc(id) + '"><span class="sd" style="--sc:' + hue(i.status) + '"></span><span class="t">' + E.esc(s.title) + '</span><span class="ac-note">' + E.esc(i.team) + "</span>" + marks(i.questions.length, i.security.length ? 1 : 0) + "</button>";
    if(open){
      h += '<div class="ac-det"><div class="ac-chips"><span class="status" style="--sc:' + hue(i.status) + '"><span class="sd"></span>' + E.esc(E.STATUS_LABEL[i.status] || i.status) + '</span><span class="ac-chip">' + E.esc(E.PATTERN_LABEL[s.type] || s.type) + "</span></div>" +
        (i.cmd ? '<p class="ac-note">Command <code>' + E.esc(i.cmd) + "</code>" + (i.evt ? ' → <code>' + E.esc(i.evt) + "</code>" : "") + "</p>" : i.evt ? '<p class="ac-note"><code>' + E.esc(i.evt) + "</code></p>" : "") +
        i.questions.map(q => '<div class="ac-q"><b>Open question</b> · ' + E.esc(q.question) + "</div>").join("") +
        (i.security.length ? '<div class="ac-s"><b>Security</b> · ' + i.security.map(E.esc).join(", ") + "</div>" : "") +
        '<div class="ac-acts"><button data-board="' + E.esc(id) + '" class="pri">Open on the board</button><button data-slide="' + E.esc(id) + '" data-n="' + n + '">Slide</button><button data-scen="' + E.esc(id) + '">Scenarios</button><button data-tl="' + E.esc(id) + '">On the timeline</button></div></div>';
    }
    return h + "</li>";
  }
  function main(){
    const id = selected, g = groupById(id);
    const ids = g ? idsOfGroup(g) : idsOfActor(id), st = stats(ids), j = journey(ids);
    const tags = g ? g.tags : ((M.actors || {})[id] || {}).tags;
    return '<header class="ac-head"><h1>' + E.esc(g ? g.title : title(id)) + (g ? ' <span class="ac-note">group</span>' : "") + "</h1>" +
      '<div class="ac-chips">' + (tags || []).map(t => '<span class="ac-chip">' + E.esc(t) + "</span>").join("") + "</div>" +
      '<p class="ac-stats"><b>' + st.slices + "</b> slices in <b>" + st.chapters + "</b> chapters" + (st.q ? ' · <span class="ac-bd q">? ' + st.q + " open</span>" : "") + (st.s ? ' · <span class="ac-bd s">' + SHIELD + st.s + " security</span>" : "") + "</p>" +
      '<div class="ac-btns"><button data-tla="' + E.esc(id) + '"' + (g ? " disabled" : "") + '>Show on the timeline</button></div></header>' +
      '<section class="ac-role"><h2>Role</h2>' + (g ? groupCard(g) : roleCard(id)) + "</section>" +
      '<section class="ac-journey"><h2>Journey</h2>' + (j.length ? j.map(c => '<div class="ac-chap"><h3><a href="' + E.chapterHref(c.ch.id) + '/model">' + (c.ch.ui ? "" : c.ch.n + ". ") + E.esc(c.ch.title) + '</a><span class="ac-note">' + c.slices.length + " of " + c.ch.slices.length + '</span></h3><ol>' + c.slices.map(row).join("") + "</ol></div>").join("") : '<p class="ac-note">No slice for this actor.</p>') + "</section>";
  }
  function paint(){
    host.querySelector(".ac-side").innerHTML = sidebar();
    host.querySelector(".ac-main").innerHTML = main();
  }

  /* ---- moves ---- */
  const chapterOf = id => T.chapters.find(c => c.slices.includes(id));
  function toBoard(id){
    const ch = chapterOf(id);
    try{ sessionStorage.setItem("emc-focus", JSON.stringify({slice:id})); }catch(_){}
    location.hash = E.chapterHref(ch.id) + "/model";
  }
  function toTimeline(actorTitle, sliceId){
    try{ if(actorTitle) sessionStorage.setItem("emc-timeline-actor", actorTitle); if(sliceId) sessionStorage.setItem("emc-last-slice", sliceId); }catch(_){}
    location.hash = "#timeline";
  }

  function init(){
    host = document.getElementById("board-actors"); if(!host) return;
    host.innerHTML = '<aside class="ac-side" aria-label="Actors"></aside><div class="ac-main"></div>';
    host.addEventListener("input", e => { if(e.target.classList.contains("ac-search")){ query = e.target.value; const pos = e.target.selectionStart; host.querySelector(".ac-side").innerHTML = sidebar(); const input = host.querySelector(".ac-search"); input.focus(); input.setSelectionRange(pos, pos); } });
    host.addEventListener("click", e => {
      const b = e.target.closest("button"); if(!b) return;
      if(b.dataset.row){ openRow = openRow === b.dataset.row ? null : b.dataset.row; paint(); return; }
      if(b.dataset.board){ toBoard(b.dataset.board); return; }
      if(b.dataset.slide){ const ch = chapterOf(b.dataset.slide); location.hash = E.chapterHref(ch.id) + "/slides/" + b.dataset.n; return; }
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
    const wanted = actorId && (all.includes(actorId) || groupById(actorId)) ? actorId : (selected && (all.includes(selected) || groupById(selected)) ? selected : all[0]);
    if(wanted !== selected){ selected = wanted; openRow = null; }
    if(!actorId && selected){ try{ history.replaceState(null, "", "#actor/" + encodeURIComponent(selected)); }catch(_){} }
    paint();
  };
})();
