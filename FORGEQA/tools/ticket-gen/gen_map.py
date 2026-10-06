"""gen_map.py — FORGEQA/plan/BUILD_MAP.html: interactive build map + merge tracker.

Usage: python3 gen_map.py [--screen-base ../ui/screens/] [--out plan/BUILD_MAP.html]
The page embeds plan/schedule.json. Screen links resolve against --screen-base (default: the
repo-relative ../ui/screens/ next to plan/). The published artifact copy uses screens/.
"""
import json, os, argparse

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))
ap = argparse.ArgumentParser()
ap.add_argument("--screen-base", default="../ui/screens/")
ap.add_argument("--out", default=os.path.join(ROOT, "plan", "BUILD_MAP.html"))
a = ap.parse_args()

S = json.load(open(os.path.join(ROOT, "plan", "schedule.json")))
T = {t["tempId"]: t for t in json.load(open(os.path.join(ROOT, "tickets", "forge-qa-tickets.json")))["tickets"]}
MOD = S["module"]
data = dict(
    module=MOD, people=S["people"], per=S["agentsPerPerson"], makespan=S["makespanDays"], agentDays=S["agentDays"], agentHours=S["agentHours"], workdays=S["workdays"],
    lastMerge=S["makespanLabel"], windows=S["mergeWindows"], hd=S["hoursPerDay"],
    critical=S["criticalPath"], screenBase=a.screen_base,
    gates=[dict(k=g["key"], n=g["name"], b=g["blocking"], d=g["reachedDay"], lb=g["reachedLabel"], m=g["members"], c=g["checks"], r=g["ifRed"]) for g in S["gates"]],
    t=[dict(id=x["id"], s=x["summary"], g=x["group"], o=x["owner"], a=x["slot"], h=x["home"], st=x["start"], en=x["end"], rd=x["ready"], sl=x["startLabel"], ml=x["mergeLabel"], rl=x["readyLabel"], hr=x["hours"], z=x["size"],
            bw=x["borrowed"], gt=x["gate"], d=x["deps"], u=x["unlocks"], l=[p.replace(MOD + "/", "") for p in x["locks"]],
            cr=x["critical"], rk=x.get("priority", x["rankDays"]), sc=[p.rsplit("/", 1)[1] for p in x["screens"]],
            w=T[x["id"]]["why"], ac=len(T[x["id"]]["acceptanceCriteria"]), pr=T[x["id"]]["priority"]) for x in S["tickets"]],
)
blob = json.dumps(data, ensure_ascii=False).replace("</", "<\\/")

PAGE = r"""<title>FORGE-QA Build Map</title>
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=IBM+Plex+Sans:wght@400;500;600;700&family=IBM+Plex+Mono:wght@400;500;600&display=swap">
<style>
/* Layout: sticky control bar, tab panes; tracker = two columns (start-now queue | board), timeline = scrollable agent × day grid */
:root{
 --ink:#182A2E;--paper:#F7FAFA;--card:#FFFFFF;--soft:#EAF1F1;--line:#D5DEDE;--muted:#56696C;--teal:#0B6E6E;--mint:#43B3AD;
 --gate:#B23A2E;--warn:#9A6212;--ok:#1E7A4F;--crit:#D9542F;
 --c-platform:#6B7A7D;--c-api:#0B6E6E;--c-worker:#23363A;--c-skills:#B8641E;--c-voice:#B0326A;--c-connectors:#3F7F3A;--c-console:#9C7A12;--c-install:#1F4E79;--c-quality:#7A2D2D;
 --on-bar:#FFFFFF;
 --f-body:"IBM Plex Sans",system-ui,-apple-system,"Segoe UI",sans-serif;--f-mono:"IBM Plex Mono",ui-monospace,"SFMono-Regular",Menlo,monospace;
}
@media (prefers-color-scheme: dark){:root:not([data-theme="light"]){
 --ink:#E3ECEC;--paper:#0E1719;--card:#152225;--soft:#1A2A2D;--line:#2B3C3F;--muted:#98AEB1;--teal:#43B3AD;--mint:#7FD3CE;
 --gate:#E57D71;--warn:#E0A95A;--ok:#6CCB97;--crit:#F08A62;
 --c-platform:#5E7174;--c-api:#137C7C;--c-worker:#3A5257;--c-skills:#B8641E;--c-voice:#B0326A;--c-connectors:#3F7F3A;--c-console:#8F7112;--c-install:#2D5E8C;--c-quality:#8A3535;
 color-scheme:dark}}
:root[data-theme="dark"]{
 --ink:#E3ECEC;--paper:#0E1719;--card:#152225;--soft:#1A2A2D;--line:#2B3C3F;--muted:#98AEB1;--teal:#43B3AD;--mint:#7FD3CE;
 --gate:#E57D71;--warn:#E0A95A;--ok:#6CCB97;--crit:#F08A62;
 --c-platform:#5E7174;--c-api:#137C7C;--c-worker:#3A5257;--c-skills:#B8641E;--c-voice:#B0326A;--c-connectors:#3F7F3A;--c-console:#8F7112;--c-install:#2D5E8C;--c-quality:#8A3535;
 color-scheme:dark}
*{box-sizing:border-box}
body{background:var(--paper);color:var(--ink);font-family:var(--f-body);font-size:14px;line-height:1.45;margin:0;padding-inline:16px;padding-block:0 48px}
.mono,code{font-family:var(--f-mono);font-size:.92em}
header.top{position:sticky;top:env(safe-area-inset-top,0px);z-index:10;background:var(--paper);border-bottom:1px solid var(--line);padding-block:14px 10px;display:flex;flex-direction:column;gap:10px}
.titlerow{display:flex;flex-wrap:wrap;align-items:baseline;gap:6px 24px}
h1{font-size:20px;font-weight:700;margin:0;letter-spacing:.005em}
.stats{display:flex;flex-wrap:wrap;gap:4px 18px;font-size:13px;color:var(--muted)}
.stats b{color:var(--ink);font-variant-numeric:tabular-nums;font-weight:600}
nav.tabs{display:flex;flex-wrap:wrap;gap:6px}
button{font:inherit;font-size:13px;color:var(--ink);background:var(--card);border:1px solid var(--line);border-radius:6px;padding:5px 11px;cursor:pointer}
button:hover{border-color:var(--teal)}
button:focus-visible,input:focus-visible,.bar:focus-visible,.row:focus-visible{outline:2px solid var(--mint);outline-offset:2px}
button[aria-selected="true"]{background:var(--teal);border-color:var(--teal);color:var(--on-bar)}
button.small{font-size:12px;padding:2px 8px}
input[type=search],input[type=text]{font:inherit;font-size:13px;color:var(--ink);background:var(--card);border:1px solid var(--line);border-radius:6px;padding:5px 9px;min-width:0}
h2{font-size:15px;font-weight:600;margin:22px 0 8px;text-wrap:balance}
h3{font-size:12px;font-weight:600;letter-spacing:.07em;text-transform:uppercase;color:var(--muted);margin:0 0 8px}
p.lead{color:var(--muted);max-width:72ch;margin:6px 0 12px}
.pane[hidden]{display:none!important}
.progress{height:8px;border-radius:4px;background:var(--soft);overflow:hidden;max-width:520px}
.progress i{display:block;height:100%;background:var(--teal);width:0}
/* tracker */
.tracker{display:grid;grid-template-columns:minmax(0,1.05fr) minmax(0,1fr);gap:18px;margin-top:14px}
@media (max-width:860px){.tracker{grid-template-columns:minmax(0,1fr)}}
.panel{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:14px;min-width:0}
.list{display:flex;flex-direction:column;gap:6px}
.row{display:grid;grid-template-columns:auto minmax(0,1fr) auto;gap:4px 10px;align-items:center;padding:7px 9px;border-radius:7px;background:var(--soft);cursor:pointer}
.row .id{font-family:var(--f-mono);font-weight:600;font-size:12.5px;display:flex;align-items:center;gap:6px}
.row .id::before{content:"";width:9px;height:9px;border-radius:2px;background:var(--gc)}
.row .sum{font-size:13px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.row .meta{grid-column:2/3;font-size:11.5px;color:var(--muted)}
.row .acts{grid-row:1/3;grid-column:3;display:flex;gap:4px}
.chip{display:inline-block;font-size:11px;font-weight:600;letter-spacing:.03em;padding:1px 6px;border-radius:4px;border:1px solid currentColor}
.chip.crit{color:var(--crit)}.chip.run{color:var(--warn)}.chip.done{color:var(--ok)}.chip.bor{color:var(--muted)}.chip.gate{color:var(--gate)}
.empty{color:var(--muted);font-size:13px;padding:6px 2px}
.io{display:flex;flex-wrap:wrap;gap:6px;align-items:center;margin-top:10px}
.io input{flex:1 1 220px}
.note{font-size:12px;color:var(--muted);margin-top:6px}
/* timeline */
.tlwrap{overflow-x:auto;border:1px solid var(--line);border-radius:10px;background:var(--card);margin-top:12px}
.tl{position:relative}
.tl .dayh{position:absolute;top:0;height:26px;font-size:11px;font-weight:600;color:var(--teal);display:flex;align-items:center;justify-content:center;border-left:1px solid var(--line)}
.tl .lane{position:absolute;left:0;right:0;border-top:1px solid var(--line)}
.tl .lane.alt{background:var(--soft)}
.tl .lname{position:absolute;left:8px;font-size:11.5px;font-weight:600;display:flex;align-items:center}
.bar{position:absolute;border-radius:5px;background:linear-gradient(90deg,var(--gc) var(--rp),color-mix(in srgb,var(--gc) 40%,var(--card)) var(--rp));color:var(--on-bar);font-size:10.5px;line-height:1.2;padding:3px 5px;overflow:hidden;cursor:pointer;border:2px solid transparent}
.bar b{font-family:var(--f-mono);font-size:11px;display:block}
.bar.cr{border-color:var(--crit)}
.bar.bw{border-style:dashed;border-color:#E0B400}
.bar.cr.bw{border-style:solid;border-color:var(--crit)}
.bar.done{opacity:.35}.bar.run{box-shadow:0 0 0 2px var(--warn) inset}
.bar.hl{outline:3px solid var(--mint);outline-offset:1px;z-index:3}
.gline{position:absolute;top:0;width:0;pointer-events:none;border-left:2px dashed var(--gate)}
.gline.blk{border-left-style:solid}
.glab{position:absolute;font-size:10.5px;font-weight:700;color:var(--gate);white-space:nowrap;transform:translateX(-100%);padding-right:4px}
.legend{display:flex;flex-wrap:wrap;gap:6px 14px;font-size:12px;margin-top:10px}
.legend span{display:inline-flex;align-items:center;gap:6px}
.legend span::before{content:"";width:11px;height:11px;border-radius:2px;background:var(--gc)}
/* gates */
.gates{display:grid;grid-template-columns:repeat(auto-fill,minmax(300px,1fr));gap:12px;margin-top:12px}
.gate{background:var(--card);border:1px solid var(--line);border-top:3px solid var(--gate);border-radius:10px;padding:12px 14px;min-width:0}
.gate h4{margin:0 0 4px;font-size:14px}.gate .sub{font-size:12px;color:var(--muted);margin-bottom:8px}
.gate ul{margin:0;padding-left:18px;font-size:12.5px}.gate li{margin:3px 0}
.gate .red{font-size:12px;margin-top:8px;color:var(--gate)}
.gstate{float:right;font-size:11px;font-weight:600}
/* table */
.twrap{overflow-x:auto;border:1px solid var(--line);border-radius:10px;background:var(--card);margin-top:10px}
table{border-collapse:collapse;width:100%;font-size:12.5px;min-width:880px}
th,td{text-align:left;padding:6px 9px;border-bottom:1px solid var(--line);vertical-align:top}
th{font-size:11px;letter-spacing:.06em;text-transform:uppercase;color:var(--muted);font-weight:600;position:sticky;top:0;background:var(--card)}
td.n{font-variant-numeric:tabular-nums;white-space:nowrap}
tr.click{cursor:pointer}tr.click:hover td{background:var(--soft)}
/* drawer */
aside#det{position:fixed;right:0;top:0;bottom:0;width:min(460px,100%);background:var(--card);border-left:1px solid var(--line);box-shadow:-12px 0 30px rgba(0,0,0,.12);z-index:20;overflow-y:auto;padding:calc(16px + env(safe-area-inset-top,0px)) 18px calc(24px + env(safe-area-inset-bottom,0px))}
aside#det h2{margin-top:4px}
.kv{display:grid;grid-template-columns:110px minmax(0,1fr);gap:5px 10px;font-size:13px}
.kv dt{color:var(--muted)}.kv dd{margin:0;min-width:0;overflow-wrap:anywhere}
a.tid{font-family:var(--f-mono);color:var(--teal);cursor:pointer;text-decoration:underline;text-underline-offset:2px;margin-right:6px}
.shots{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;margin-top:8px}
.shots a{display:block;font-size:11px;color:var(--teal)}
.shots img{width:100%;border:1px solid var(--line);border-radius:6px;display:block;aspect-ratio:16/10;object-fit:cover;object-position:top}
@media (prefers-reduced-motion:no-preference){.bar,.row{transition:opacity .15s,background .15s}}
</style>

<header class="top">
 <div class="titlerow"><h1>FORGE-QA Build Map</h1>
  <div class="stats" id="stats"></div></div>
 <div style="display:flex;flex-wrap:wrap;gap:10px;align-items:center">
  <nav class="tabs" role="tablist" aria-label="Views">
   <button role="tab" id="tab-tracker" aria-selected="true" data-pane="tracker">Tracker</button>
   <button role="tab" id="tab-timeline" aria-selected="false" data-pane="timeline">Agent timeline</button>
   <button role="tab" id="tab-gates" aria-selected="false" data-pane="gates">Gates</button>
   <button role="tab" id="tab-tickets" aria-selected="false" data-pane="tickets">All tickets</button>
  </nav>
  <div class="progress" style="flex:1 1 160px" aria-label="merged"><i id="prog"></i></div>
  <span id="progtxt" class="mono" style="font-size:12px;color:var(--muted)"></span>
 </div>
</header>

<section class="pane" id="pane-tracker">
 <p class="lead">Mark tickets as <b>started</b> and <b>merged</b> as your agents finish. <b>Start now</b> always lists what is unblocked, in critical-path order, with the planned person and agent window. It is the same rule as <code>next.py</code>: every blocker merged and no lock folder shared with a running ticket.</p>
 <div class="tracker">
  <div class="panel"><h3 id="h-start">Start now</h3><div class="list" id="startnow"></div>
   <h3 style="margin-top:16px" id="h-held">Held by a lock</h3><div class="list" id="held"></div></div>
  <div class="panel"><h3 id="h-run">Running</h3><div class="list" id="running"></div>
   <h3 style="margin-top:16px" id="h-next">Next up (one blocker left)</h3><div class="list" id="nextup"></div>
   <div class="io"><input type="text" id="io" placeholder="Paste merged ids, e.g. P-001, P-003" aria-label="Merged ticket ids">
    <button id="apply">Mark merged</button><button id="copy">Copy merged list</button><button id="reset">Reset</button></div>
   <div class="note" id="ionote">Progress is kept in this browser only. Share it with your team by copying the merged list.</div></div>
 </div>
</section>

<section class="pane" id="pane-timeline" hidden>
 <p class="lead">One row per Cloud Agent window. Each bar is one ticket on one branch: solid while the agent works, pale while the green PR waits for the next merge window (dotted lines). Orange outline = critical path, dashed = borrowed from another person's lane, red lines = gates. Click a bar for details.</p>
 <div class="legend" id="legend"></div>
 <div class="tlwrap"><div class="tl" id="tl"></div></div>
</section>

<section class="pane" id="pane-gates" hidden>
 <p class="lead">A gate runs the moment its last ticket merges. G0 and G1 stop everyone; later gates stop only the lane that is red.</p>
 <div class="gates" id="gates"></div>
</section>

<section class="pane" id="pane-tickets" hidden>
 <div style="display:flex;flex-wrap:wrap;gap:8px;margin-top:12px"><input type="search" id="q" placeholder="Filter by id, words, folder, person" aria-label="Filter tickets" style="flex:1 1 260px"></div>
 <div class="twrap"><table><thead><tr><th>Ticket</th><th>Summary</th><th>Agent</th><th>Size</th><th>Start window</th><th>Blockers</th><th>Unlocks</th><th>Gate</th></tr></thead><tbody id="tb"></tbody></table></div>
</section>

<aside id="det" hidden aria-label="Ticket details"></aside>

<script id="data" type="application/json">__DATA__</script>
<script>
const D=JSON.parse(document.getElementById('data').textContent);
const T=Object.fromEntries(D.t.map(x=>[x.id,x]));
const GN={platform:'Platform + ports',api:'API',worker:'Worker / stages',skills:'Skills',voice:'Voice',connectors:'Connectors',console:'Console UI',install:'Install / CLI',quality:'Forge + E2E + quality'};
const KEY='forgeqa-buildmap-v3';
let st={merged:[],running:[]};
try{const s=JSON.parse(localStorage.getItem(KEY)||'null');if(s&&Array.isArray(s.merged))st=s}catch(e){}
const save=()=>{try{localStorage.setItem(KEY,JSON.stringify(st))}catch(e){}};
const esc=s=>String(s).replace(/[&<>"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
const dayLbl=t=>{const d=Math.floor(t+1e-9);return `Day ${d+1} ${t-d<.49?'AM':'PM'}`};
const ov=(a,b)=>a===b||a.startsWith(b.replace(/\/$/,'')+'/')||b.startsWith(a.replace(/\/$/,'')+'/');
const gc=g=>`var(--c-${g})`;
document.getElementById('stats').innerHTML=
 `<span><b>${D.t.length}</b> tickets</span><span><b>${D.people.length} × ${D.per}</b> agent windows</span><span>merges <b>${D.windows.join(' · ')}</b></span><span><b>${D.agentHours}</b> agent-hours</span><span>last merge <b>${D.lastMerge}</b> (${D.workdays} working days)</span><span>spec pack <b class="mono">${D.module}/</b> · repo ADDI/HOS-FORGEQA</span>`;

function state(id){return st.merged.includes(id)?'done':st.running.includes(id)?'run':'todo'}
function row(x,acts,meta){
 return `<div class="row" tabindex="0" data-id="${x.id}" style="--gc:${gc(x.g)}"><span class="id">${x.id}</span><span class="sum">${esc(x.s)}</span>
 <span class="acts">${acts}</span><span class="meta">${meta}</span></div>`}
function renderTracker(){
 const M=new Set(st.merged),R=new Set(st.running);
 const ready=[],held=[],next=[];
 for(const x of D.t){ if(M.has(x.id)||R.has(x.id))continue;
  const left=x.d.filter(b=>!M.has(b));
  if(left.length===0){const c=st.running.find(r=>T[r].l.some(a=>x.l.some(b=>ov(a,b))));(c?held:ready).push([x,c])}
  else if(left.length===1)next.push([x,left[0]]);}
 const by=(p,q)=>q[0].rk-p[0].rk||p[0].id.localeCompare(q[0].id);
 ready.sort(by);held.sort(by);next.sort(by);
 const free=D.people.length*D.per-st.running.length;
 document.getElementById('h-start').textContent=`Start now · ${ready.length} ready · ${free} free agent window${free===1?'':'s'}`;
 document.getElementById('startnow').innerHTML=ready.map(([x])=>row(x,`<button class="small" data-act="start" data-id="${x.id}">Started</button>`,
  `${x.cr?'<span class="chip crit">critical</span> ':''}${x.z} · planned <b>${x.o} · agent ${x.a}</b>${x.bw?` (home ${x.h})`:''} · ${x.l.slice(0,2).map(esc).join(', ')}`)).join('')||'<div class="empty">Nothing is unblocked. Merge a running ticket to release more work.</div>';
 document.getElementById('held').innerHTML=held.map(([x,c])=>row(x,'',`waits for ${c} to merge (shared folder)`)).join('')||'<div class="empty">No lock waits.</div>';
 document.getElementById('h-run').textContent=`Running · ${st.running.length}`;
 document.getElementById('running').innerHTML=st.running.map(id=>T[id]).map(x=>row(x,`<button class="small" data-act="merge" data-id="${x.id}">Merged</button><button class="small" data-act="unstart" data-id="${x.id}" aria-label="Undo start">Undo</button>`,
  `<span class="chip run">running</span> ${x.o} · agent ${x.a} · unlocks ${x.u.length?x.u.join(', '):'—'}`)).join('')||'<div class="empty">No agents running. Start the first ticket on the left.</div>';
 document.getElementById('nextup').innerHTML=next.slice(0,14).map(([x,b])=>row(x,'',`after <b>${b}</b> merges · ${x.o} · agent ${x.a}`)).join('')||'<div class="empty">—</div>';
 const pct=st.merged.length/D.t.length*100;
 document.getElementById('prog').style.width=pct+'%';
 document.getElementById('progtxt').textContent=`${st.merged.length}/${D.t.length} merged`;
 renderTimelineState();renderGateState();
}
document.addEventListener('click',e=>{
 const b=e.target.closest('button[data-act]');
 if(b){e.stopPropagation();const id=b.dataset.id,a=b.dataset.act;
  if(a==='start'&&!st.running.includes(id))st.running.push(id);
  if(a==='merge'){st.running=st.running.filter(r=>r!==id);if(!st.merged.includes(id))st.merged.push(id)}
  if(a==='unstart')st.running=st.running.filter(r=>r!==id);
  if(a==='unmerge')st.merged=st.merged.filter(r=>r!==id);
  save();renderTracker();if(!document.getElementById('det').hidden)openDet(id);return}
 const r=e.target.closest('[data-id]');if(r&&!e.target.closest('button')){openDet(r.dataset.id);return}
 const l=e.target.closest('a.tid');if(l){openDet(l.dataset.to)}
});
document.addEventListener('keydown',e=>{if(e.key==='Enter'){const r=e.target.closest&&e.target.closest('[data-id]');if(r&&!e.target.closest('button'))openDet(r.dataset.id)}if(e.key==='Escape')document.getElementById('det').hidden=true});
document.getElementById('apply').onclick=()=>{
 const ids=(document.getElementById('io').value.toUpperCase().match(/[A-Z]-\d{3}/g)||[]);
 const bad=ids.filter(i=>!T[i]);const good=ids.filter(i=>T[i]);
 for(const i of good){if(!st.merged.includes(i))st.merged.push(i);st.running=st.running.filter(r=>r!==i)}
 document.getElementById('ionote').textContent=good.length?`Marked ${good.length} merged.`+(bad.length?` Unknown ids ignored: ${bad.join(', ')}.`:''):'No ticket ids found. Use ids like P-001, W-014.';
 save();renderTracker()};
document.getElementById('copy').onclick=()=>{const txt=st.merged.join(', ')||'(none)';const n=document.getElementById('ionote');
 navigator.clipboard.writeText(txt).then(()=>n.textContent='Copied merged list.',()=>{const i=document.getElementById('io');i.value=txt;i.select();n.textContent='Copy blocked here. The list is selected in the box; press Ctrl/Cmd+C.'})};
let resetArm=false;
document.getElementById('reset').onclick=e=>{const b=e.target;if(!resetArm){resetArm=true;b.textContent='Click again to clear';setTimeout(()=>{resetArm=false;b.textContent='Reset'},3000);return}
 resetArm=false;b.textContent='Reset';st={merged:[],running:[]};save();renderTracker();document.getElementById('ionote').textContent='Cleared.'};

// timeline
const DW=92,RH=48,LAB=118,HEAD=26,GAP=16;
function buildTimeline(){
 const days=Math.ceil(D.makespan);const tl=document.getElementById('tl');let h='';let y=HEAD+34;const rows={};
 D.people.forEach((p,pi)=>{if(pi)y+=GAP;for(let k=1;k<=D.per;k++){rows[p+k]=y;h+=`<div class="lane${k%2?' alt':''}" style="top:${y}px;height:${RH}px"></div><div class="lname" style="top:${y}px;height:${RH}px">${esc(p)} · agent ${k}</div>`;y+=RH}});
 for(let d=0;d<days;d++){h+=`<div class="dayh" style="left:${LAB+d*DW}px;width:${DW}px;top:34px">Day ${d+1}</div><div class="gline" style="left:${LAB+d*DW}px;top:${HEAD+34}px;height:${y-HEAD-34}px;border-left:1px solid var(--line)"></div>`;
  for(const wl of D.windows.slice(0,-1)){const [hh,mi]=wl.split(':').map(Number);const fx=((hh-8)+mi/60)/D.hd;h+=`<div class="gline" style="left:${LAB+(d+fx)*DW}px;top:${HEAD+34}px;height:${y-HEAD-34}px;border-left:1px dotted var(--line)" title="merge ${wl}"></div>`}}
 for(const x of D.t){const l=LAB+x.st*DW+2,w=(x.en-x.st)*DW-4;
  const rp=Math.max(0,Math.min(100,(x.rd-x.st)/(x.en-x.st)*100));
  h+=`<div class="bar${x.cr?' cr':''}${x.bw?' bw':''}" tabindex="0" data-id="${x.id}" style="--gc:${gc(x.g)};--rp:${rp}%;left:${l}px;top:${rows[x.o+x.a]+3}px;width:${w}px;height:${RH-6}px" title="${esc(x.id+' '+x.s+' · start '+x.sl+' · green '+x.rl+' · merge '+x.ml)}"><b>${x.id}</b>${esc(x.s)}</div>`}
 const ends=[];[...D.gates].sort((a,b)=>a.d-b.d).forEach(g=>{const x=LAB+g.d*DW;const lbl=`${g.k} ${g.n.split(' (')[0]}`;const w=lbl.length*6.4;
  let r=ends.findIndex(e=>x-w>e+6);if(r<0){r=ends.length;ends.push(0)}ends[r]=x;
  h+=`<div class="gline${g.b?' blk':''}" style="left:${x}px;top:${4+r*14+12}px;height:${y-(4+r*14+12)}px"></div><div class="glab" style="left:${x}px;top:${4+r*14}px">${esc(lbl)}</div>`});
 tl.style.width=(LAB+days*DW+12)+'px';tl.style.height=(y+8)+'px';tl.innerHTML=h;
 document.getElementById('legend').innerHTML=Object.keys(GN).map(g=>`<span style="--gc:${gc(g)}">${GN[g]}</span>`).join('');
}
function renderTimelineState(){document.querySelectorAll('.bar').forEach(b=>{const s=state(b.dataset.id);b.classList.toggle('done',s==='done');b.classList.toggle('run',s==='run')})}

// gates
function renderGates(){document.getElementById('gates').innerHTML=D.gates.map(g=>`<div class="gate"><span class="gstate" id="gs-${g.k}"></span><h4>${g.k} · ${esc(g.n)}</h4>
 <div class="sub">${g.b?'Blocking for everyone':'Stops only the red lane'} · forecast ${g.lb} merge window · ${g.m.length} tickets</div>
 <ul>${g.c.map(c=>`<li>${esc(c).replace(/`([^`]+)`/g,'<code>$1</code>')}</li>`).join('')}</ul>
 <div class="red"><b>If red:</b> ${esc(g.r)}</div>
 <div class="note">Tickets: ${g.m.map(i=>`<a class="tid" data-to="${i}">${i}</a>`).join('')}</div></div>`).join('')}
function renderGateState(){for(const g of D.gates){const el=document.getElementById('gs-'+g.k);if(!el)continue;const n=g.m.filter(i=>st.merged.includes(i)).length;
 el.innerHTML=n===g.m.length?'<span class="chip done">reached — run checks</span>':`${n}/${g.m.length} merged`}}

// table
function renderTable(){const q=document.getElementById('q').value.trim().toLowerCase();
 document.getElementById('tb').innerHTML=[...D.t].sort((a,b)=>a.st-b.st||a.id.localeCompare(b.id)).filter(x=>!q||[x.id,x.s,x.o,x.g,x.l.join(' ')].join(' ').toLowerCase().includes(q)).map(x=>
 `<tr class="click" data-id="${x.id}"><td class="mono"><b>${x.id}</b>${x.cr?' <span class="chip crit">crit</span>':''}</td><td>${esc(x.s)}</td><td class="n">${esc(x.o)} · a${x.a}${x.bw?' <span class="chip bor">borrowed</span>':''}</td><td class="n">${x.z}</td><td class="n">${x.sl}</td><td class="mono">${x.d.join(', ')||'—'}</td><td class="mono">${x.u.join(', ')||'—'}</td><td>${x.gt}</td></tr>`).join('')}
document.getElementById('q').addEventListener('input',renderTable);

// drawer
function openDet(id){const x=T[id];if(!x)return;const s=state(id);const el=document.getElementById('det');
 document.querySelectorAll('.bar.hl').forEach(b=>b.classList.remove('hl'));const bar=document.querySelector(`.bar[data-id="${id}"]`);if(bar)bar.classList.add('hl');
 const shots=x.sc.map(f=>`<a href="${D.screenBase}${f}" target="_blank" rel="noopener"><img loading="lazy" src="${D.screenBase}${f}" alt="Screen ${esc(f)}">${esc(f)}</a>`).join('');
 const acts=s==='todo'?`<button data-act="start" data-id="${id}">Mark started</button>`:s==='run'?`<button data-act="merge" data-id="${id}">Mark merged</button> <button data-act="unstart" data-id="${id}">Undo start</button>`:`<button data-act="unmerge" data-id="${id}">Undo merge</button>`;
 el.innerHTML=`<div style="display:flex;justify-content:space-between;gap:8px;align-items:center"><span class="mono" style="font-weight:600">${id}</span><button id="close">Close</button></div>
 <h2>${esc(x.s)}</h2>
 <div style="display:flex;gap:6px;flex-wrap:wrap;align-items:center;margin-bottom:10px">${x.cr?'<span class="chip crit">critical path</span>':''}<span class="chip ${s==='done'?'done':s==='run'?'run':'bor'}">${s==='done'?'merged':s==='run'?'running':'not started'}</span><span class="chip gate">${x.gt}</span></div>
 <dl class="kv"><dt>Agent</dt><dd>${esc(x.o)} · agent ${x.a}${x.bw?` (borrowed; home lane ${esc(x.h)})`:''}</dd>
 <dt>Forecast</dt><dd>start ${x.sl} · PR green ≈ ${x.rl} · merge ${x.ml} · ${x.z} (${x.hr} h)</dd>
 <dt>Start when</dt><dd>${x.d.length?x.d.map(b=>`<a class="tid" data-to="${b}">${b}</a>${st.merged.includes(b)?'✓':''}`).join(' '):'no blockers'}</dd>
 <dt>Unlocks</dt><dd>${x.u.map(b=>`<a class="tid" data-to="${b}">${b}</a>`).join(' ')||'—'}</dd>
 <dt>Lock folders</dt><dd class="mono">${x.l.map(esc).join('<br>')}</dd>
 <dt>Area</dt><dd>${GN[x.g]} · ${x.pr} · ${x.ac} acceptance criteria</dd>
 <dt>Ticket file</dt><dd class="mono">${D.module}/tickets/forge-qa-tickets.json</dd></dl>
 <p style="font-size:13px;margin:12px 0">${esc(x.w)}</p>
 ${x.sc.length?`<h3>Design screens (${D.module}/ui/screens/)</h3><div class="shots">${shots}</div>`:''}
 <div style="margin-top:14px;display:flex;gap:6px;flex-wrap:wrap">${acts}</div>`;
 el.hidden=false;document.getElementById('close').onclick=()=>{el.hidden=true;document.querySelectorAll('.bar.hl').forEach(b=>b.classList.remove('hl'))}}

// tabs
const panes=['tracker','timeline','gates','tickets'];
function show(p){panes.forEach(k=>{document.getElementById('pane-'+k).hidden=k!==p;document.getElementById('tab-'+k).setAttribute('aria-selected',k===p)});try{localStorage.setItem(KEY+'-tab',p)}catch(e){}}
document.querySelectorAll('[role=tab]').forEach(b=>b.onclick=()=>show(b.dataset.pane));
buildTimeline();renderGates();renderTable();renderTracker();
let tab=(location.hash||'').slice(1);if(!panes.includes(tab)){try{tab=localStorage.getItem(KEY+'-tab')}catch(e){}}show(panes.includes(tab)?tab:'tracker');
</script>
"""
html = PAGE.replace("__DATA__", blob)
if a.out.endswith("plan/BUILD_MAP.html"):
    html = "<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1, viewport-fit=cover\">\n" + html.replace("<header class=\"top\">", "</head><body>\n<header class=\"top\">", 1) + "</body></html>\n"
open(a.out, "w").write(html)
print("wrote", a.out, len(html) // 1024, "KB")
