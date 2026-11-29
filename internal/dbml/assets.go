package dbml

// dbmlCSS and dbmlJS are inlined into every rendered schema page so the file
// stays a single, offline-friendly artifact.
const dbmlCSS = `
:root{
  color-scheme: light;
  --bg:#f4f6f9;
  --panel:#ffffff;
  --panel-2:#f8fafc;
  --fg:#17212b;
  --muted:#65758a;
  --line:#dfe6ee;
  --line-strong:#c7d2df;
  --accent:#2563eb;
  --accent-2:#7c3aed;
  --accent-soft:#eef4ff;
  --edge:#93a3b8;
  --grid-dot:#d5dee9;
  --canvas-a:#fbfcfe;
  --canvas-b:#f1f5f9;
  --row-hover:#f8fafc;
  --code-bg:#f1f5f9;
  --warn:#b45309;
  --shadow:0 1px 2px rgba(15,23,42,.05),0 18px 45px -28px rgba(15,23,42,.35);
  --pk-bg:#fff7ed;--pk-fg:#9a3412;--pk-bd:#fed7aa;
  --fk-bg:#eff6ff;--fk-fg:#1d4ed8;--fk-bd:#bfdbfe;
  --uq-bg:#f5f3ff;--uq-fg:#6d28d9;--uq-bd:#ddd6fe;
  --nn-bg:#f1f5f9;--nn-fg:#475569;--nn-bd:#e2e8f0;
  --inc-bg:#ecfdf5;--inc-fg:#047857;--inc-bd:#a7f3d0;
}
html[data-theme="dark"]{
  color-scheme: dark;
  --bg:#0a0f16;
  --panel:#111923;
  --panel-2:#0d151e;
  --fg:#e6edf5;
  --muted:#93a4b8;
  --line:#223041;
  --line-strong:#35485e;
  --accent:#6ea8ff;
  --accent-2:#a78bfa;
  --accent-soft:#14233a;
  --edge:#41566d;
  --grid-dot:#1b2836;
  --canvas-a:#0c141d;
  --canvas-b:#090f16;
  --row-hover:#0e1822;
  --code-bg:#0b131c;
  --warn:#fbbf24;
  --shadow:0 1px 2px rgba(0,0,0,.4),0 22px 55px -30px rgba(0,0,0,.9);
  --pk-bg:#3a1d09;--pk-fg:#fdba74;--pk-bd:#7c2d12;
  --fk-bg:#12233f;--fk-fg:#93c5fd;--fk-bd:#1e3a5f;
  --uq-bg:#241a3f;--uq-fg:#c4b5fd;--uq-bd:#4c1d95;
  --nn-bg:#1a2533;--nn-fg:#cbd5e1;--nn-bd:#334155;
  --inc-bg:#0c2a22;--inc-fg:#6ee7b7;--inc-bd:#065f46;
}
*{box-sizing:border-box}
html{scroll-behavior:smooth}
body{
  margin:0;
  color:var(--fg);
  background:
    radial-gradient(1200px 600px at 15% -10%, rgba(37,99,235,.07), transparent 60%),
    radial-gradient(900px 500px at 95% 0%, rgba(124,58,237,.06), transparent 55%),
    var(--bg);
  font:15px/1.55 -apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Hiragino Sans GB","Microsoft YaHei",sans-serif;
  -webkit-font-smoothing:antialiased;
  text-rendering:optimizeLegibility;
}
.shell{max-width:1560px;margin:0 auto;padding:26px clamp(16px,3vw,40px) 64px}
code{font-family:ui-monospace,SFMono-Regular,"SF Mono",Menlo,Consolas,"Liberation Mono",monospace}

.top{display:flex;justify-content:space-between;align-items:flex-start;gap:24px;padding:2px 2px 18px}
.brand{display:flex;align-items:baseline;gap:8px;font-size:12px;letter-spacing:.02em}
.brand-mark{font-weight:800;font-size:13px;letter-spacing:-.02em}
.brand-sub{color:var(--muted);text-transform:uppercase;letter-spacing:.14em;font-size:10px}
h1{margin:12px 0 6px;font-size:clamp(24px,3vw,34px);line-height:1.15;letter-spacing:-.025em;font-weight:700}
.subline{font:12px/1.5 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;color:var(--muted)}
.chips{display:flex;flex-wrap:wrap;gap:7px;margin-top:14px}
.chip{border:1px solid var(--line);background:var(--panel);border-radius:999px;padding:4px 11px;font-size:12px;color:var(--muted);box-shadow:0 1px 1px rgba(15,23,42,.03)}
.chip b{color:var(--fg);font-variant-numeric:tabular-nums;font-weight:650}
.top-actions{display:flex;gap:8px;padding-top:2px}
.icon-btn{width:38px;height:38px;border-radius:11px;border:1px solid var(--line);background:var(--panel);color:var(--fg);font-size:17px;cursor:pointer;box-shadow:0 1px 2px rgba(15,23,42,.04);transition:border-color .15s,transform .15s}
.icon-btn:hover{border-color:var(--line-strong);transform:translateY(-1px)}

.tabs{display:inline-flex;gap:3px;padding:4px;margin:2px 0 16px;background:var(--panel);border:1px solid var(--line);border-radius:13px;box-shadow:0 1px 2px rgba(15,23,42,.04)}
.tab{border:0;background:transparent;color:var(--muted);font:600 13.5px/1 inherit;padding:9px 19px;border-radius:9px;cursor:pointer;transition:background .16s,color .16s}
.tab:hover{color:var(--fg)}
.tab.active{background:var(--fg);color:var(--bg);box-shadow:0 4px 12px -6px rgba(15,23,42,.5)}

.panel{background:var(--panel);border:1px solid var(--line);border-radius:18px;overflow:hidden;box-shadow:var(--shadow)}
.hidden{display:none!important}
.toolbar{display:flex;align-items:center;gap:12px;flex-wrap:wrap;padding:11px 14px;border-bottom:1px solid var(--line);background:linear-gradient(180deg,var(--panel),var(--panel-2))}
.search{display:flex;align-items:center;gap:8px;flex:0 1 350px;min-width:230px;padding:7px 11px;background:var(--panel);border:1px solid var(--line);border-radius:10px;color:var(--muted);transition:border-color .15s,box-shadow .15s}
.search:focus-within{border-color:var(--accent);box-shadow:0 0 0 3px color-mix(in srgb,var(--accent) 16%,transparent)}
.search span{font-size:15px;line-height:1}
.search input{flex:1;min-width:0;border:0;outline:0;background:transparent;color:var(--fg);font:13px/1.4 inherit}
.search input::placeholder{color:var(--muted)}
.zoom{display:flex;gap:3px;padding:3px;border:1px solid var(--line);border-radius:10px;background:var(--panel)}
.ghost{border:0;background:transparent;color:var(--muted);font:600 12px/1 ui-monospace,Menlo,Consolas,monospace;padding:7px 10px;border-radius:7px;cursor:pointer;min-width:32px}
.ghost:hover{background:var(--panel-2);color:var(--fg)}
.legend{margin-left:auto;display:flex;align-items:center;gap:14px;font-size:12px;color:var(--muted)}
.legend span{display:inline-flex;align-items:center;gap:6px;white-space:nowrap}
.dot{display:inline-block;width:17px;height:0;border-top:2px solid var(--edge);position:relative}
.dot.one::after{content:"";position:absolute;right:-1px;top:-4px;height:8px;border-right:2px solid var(--edge)}
.dot.many::after{content:"";position:absolute;right:-1px;top:-4px;height:8px;width:7px;border-right:2px solid var(--edge);border-top:2px solid var(--edge);border-bottom:2px solid var(--edge);transform:scaleX(-1)}
.legend-note{color:var(--muted);opacity:.8}
.result-count{margin-left:auto;font-size:12px;color:var(--muted);font-variant-numeric:tabular-nums}

.canvas-wrap{position:relative;height:clamp(480px,calc(100vh - 300px),860px);overflow:hidden;cursor:grab;touch-action:none;
  background:
    radial-gradient(circle at 1px 1px,var(--grid-dot) 1px,transparent 0) 0 0/22px 22px,
    linear-gradient(180deg,var(--canvas-a),var(--canvas-b));
}
.canvas-wrap.grabbing{cursor:grabbing}
#schema-svg{display:block;width:100%;height:100%;user-select:none;-webkit-user-select:none}
#schema-svg text{pointer-events:none}
.tbl{cursor:pointer;transition:opacity .18s}
.tbl .node-bg{fill:var(--panel);stroke:var(--line-strong);stroke-width:1;transition:stroke .15s}
.tbl:hover .node-bg{stroke:var(--accent);stroke-width:1.5}
.tbl{filter:drop-shadow(0 3px 7px rgba(15,23,42,.09))}
html[data-theme="dark"] .tbl{filter:drop-shadow(0 4px 10px rgba(0,0,0,.55))}
.node-stripe{opacity:.95}
.t-name{font:650 13px/1 -apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC",sans-serif;fill:var(--fg)}
.t-alias{font:10px/1 ui-monospace,Menlo,Consolas,monospace;fill:var(--muted)}
.t-group{font:600 9.5px/1 ui-monospace,Menlo,Consolas,monospace;letter-spacing:.02em;opacity:.9}
.t-comment{font:10px/1 -apple-system,"PingFang SC",sans-serif;fill:var(--muted)}
.c-name{font:11.5px/1 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;fill:var(--fg)}
.c-name.c-fk{fill:var(--accent)}
.c-type{font:10px/1 ui-monospace,Menlo,Consolas,monospace;fill:var(--muted)}
.c-marks{font:8.5px/1 ui-monospace,Menlo,Consolas,monospace;fill:var(--muted);letter-spacing:.05em}
.c-pk-dot{fill:var(--accent)}
.c-empty{font:10.5px/1 -apple-system,"PingFang SC",sans-serif;fill:var(--muted)}
.group-box{pointer-events:none}
.group-label{font:600 11px/1 -apple-system,"PingFang SC",sans-serif;fill:var(--muted);letter-spacing:.03em}
.edge path{fill:none;stroke:var(--edge);stroke-width:1.6;color:var(--edge);stroke-linecap:round;stroke-linejoin:round;opacity:.85;transition:stroke .15s,stroke-width .15s,opacity .18s}
.edge:hover path{stroke:var(--accent);stroke-width:2}
.edge.back path{opacity:.95}
.edge.m2m path{stroke-dasharray:2 3}
.edge.is-dim{opacity:.08}
.tbl.is-dim{opacity:.14}
.tbl.is-hit .node-bg{stroke:var(--accent);stroke-width:2.5}
.tbl.is-hit{opacity:1}

.project-note{margin:16px;padding:15px 17px;border:1px solid var(--line);border-left:3px solid var(--accent);border-radius:0 12px 12px 0;background:var(--accent-soft)}
.project-note b{font-family:ui-monospace,Menlo,Consolas,monospace;font-size:13px}
.project-note p{margin:6px 0 0;font-size:13px;color:var(--muted)}

.dict-card{margin:16px;padding:18px;background:var(--panel);border:1px solid var(--line);border-radius:14px;box-shadow:0 1px 2px rgba(15,23,42,.03);transition:border-color .16s}
.dict-card:hover{border-color:var(--line-strong)}
.dict-head{display:flex;justify-content:space-between;align-items:flex-start;gap:16px}
.dict-head h3{margin:0;font:650 17px/1.25 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;letter-spacing:-.02em}
.alias{font:400 11px/1 ui-monospace,Menlo,Consolas,monospace;color:var(--muted)}
.meta{margin-top:6px;font-size:12px;color:var(--muted)}
.group-chip{flex:0 0 auto;display:inline-block;padding:3px 9px;border:1px solid color-mix(in srgb,var(--gc) 40%,transparent);border-radius:999px;background:color-mix(in srgb,var(--gc) 11%,transparent);color:var(--gc);font:600 10.5px/1.5 ui-monospace,Menlo,Consolas,monospace;white-space:nowrap}
.note{margin:11px 0 0;font-size:13px;color:var(--muted)}
.table-wrap{margin-top:12px;overflow:auto;border:1px solid var(--line);border-radius:10px}
table{width:100%;min-width:720px;border-collapse:collapse;font-size:13px}
thead th{position:sticky;top:0;z-index:1;background:var(--panel-2);text-align:left;font:600 10.5px/1.4 -apple-system,"PingFang SC",sans-serif;letter-spacing:.06em;text-transform:uppercase;color:var(--muted);padding:8px 11px;border-bottom:1px solid var(--line)}
td{padding:8px 11px;border-bottom:1px solid var(--line);vertical-align:top}
tbody tr:last-child td{border-bottom:0}
tbody tr:hover{background:var(--row-hover)}
.colname{font-weight:650;background:transparent;border:0;padding:0;font-size:12px}
.type{background:transparent;border:0;padding:0;color:var(--accent-2);font-size:12px}
.cons{white-space:nowrap}
.badge{display:inline-block;padding:0 5px;border:1px solid;border-radius:4px;font:9.5px/1.7 ui-monospace,Menlo,Consolas,monospace;letter-spacing:.03em;vertical-align:1px}
.badge.pk{background:var(--pk-bg);color:var(--pk-fg);border-color:var(--pk-bd)}
.badge.fk{background:var(--fk-bg);color:var(--fk-fg);border-color:var(--fk-bd)}
.badge.uq{background:var(--uq-bg);color:var(--uq-fg);border-color:var(--uq-bd)}
.badge.nn{background:var(--nn-bg);color:var(--nn-fg);border-color:var(--nn-bd)}
.badge.inc{background:var(--inc-bg);color:var(--inc-fg);border-color:var(--inc-bd)}
.fk-target{font:10.5px/1 ui-monospace,Menlo,Consolas,monospace;color:var(--muted);margin-left:2px}
td code{background:var(--code-bg);border:1px solid var(--line);border-radius:4px;padding:1px 5px;font-size:11.5px}
td .colname,td .type{background:transparent;border:0;padding:0}
.note-cell{max-width:430px;color:var(--muted)}
.muted{color:var(--muted)}
.card-foot{display:flex;gap:12px;margin-top:12px;padding-top:11px;border-top:1px dashed var(--line);font-size:12px;color:var(--muted)}
.foot-label{flex:0 0 34px;font-weight:650;color:var(--fg);font-size:11px;letter-spacing:.06em;text-transform:uppercase;padding-top:2px}
.idx{list-style:none;margin:0;padding:0;display:flex;flex-direction:column;gap:4px;min-width:0}
.idx li{line-height:1.5}
.idx code{background:transparent;border:0;padding:0;color:var(--fg);font-size:11.5px}
.idx .muted{font-size:11px}

.section-head{margin:26px 18px 10px;font:600 11px/1 -apple-system,"PingFang SC",sans-serif;letter-spacing:.12em;text-transform:uppercase;color:var(--muted)}
.enum-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(250px,1fr));gap:12px;margin:0 16px 24px}
.enum-card{padding:12px 14px;background:var(--panel-2);border:1px solid var(--line);border-radius:12px}
.enum-head{font:650 12.5px/1.4 ui-monospace,Menlo,Consolas,monospace;margin-bottom:7px}
.enum-card ul{list-style:none;margin:0;padding:0;display:flex;flex-direction:column;gap:5px;font-size:12px}
.enum-card li{display:flex;gap:8px;align-items:baseline}
.enum-card li code{font-size:11.5px}
.enum-card li span{color:var(--muted);font-size:11.5px}

.warnings{margin:16px;padding:11px 14px;border:1px solid var(--line);border-radius:10px;background:var(--panel-2);font-size:13px}
.warnings summary{cursor:pointer;color:var(--warn);font-weight:600}
.warnings ul{margin:8px 0 0;padding-left:20px;color:var(--muted)}
.warnings li{margin:3px 0}

.empty{padding:86px 24px;text-align:center;color:var(--muted)}
.empty-icon{font-size:36px;line-height:1;color:var(--line-strong);margin-bottom:6px}
.empty h2{margin:6px 0;font-size:18px;color:var(--fg)}
.empty p{margin:6px 0 0;font-size:13px}
.empty code{background:var(--code-bg);border:1px solid var(--line);border-radius:5px;padding:2px 6px}

@media (max-width:860px){
  .shell{padding:18px 13px 44px}
  .top{gap:12px}
  .legend-note{display:none}
  .search{flex:1 1 100%}
  .canvas-wrap{height:64vh;min-height:420px}
  .dict-card{margin:12px;padding:14px}
  .note-cell{max-width:260px}
}
@media (prefers-reduced-motion:reduce){
  *{scroll-behavior:auto!important;transition:none!important}
}
@media print{
  body{background:#fff}
  .top-actions,.toolbar,.tabs{display:none!important}
  .panel{border:0;box-shadow:none}
  .hidden{display:block!important}
  #panel-diagram{display:none!important}
  .dict-card{break-inside:avoid;box-shadow:none}
}
`

const dbmlJS = `
(function(){
  var root=document.documentElement;
  var btn=document.getElementById('theme-toggle');
  function current(){return root.getAttribute('data-theme')==='dark'?'dark':'light'}
  function paintButton(){
    if(!btn)return;
    btn.textContent=current()==='dark'?'☀':'☾';
    btn.title=current()==='dark'?'切换浅色':'切换深色';
  }
  if(!window.__md2xThemeExplicit){
    try{
      var saved=localStorage.getItem('md2x-theme');
      if(saved==='light'||saved==='dark')root.setAttribute('data-theme',saved);
    }catch(e){}
  }
  paintButton();
  if(btn){
    btn.addEventListener('click',function(){
      var next=current()==='dark'?'light':'dark';
      root.setAttribute('data-theme',next);
      try{localStorage.setItem('md2x-theme',next)}catch(e){}
      paintButton();
    });
  }

  var fit=function(){};
  var svg=document.getElementById('schema-svg');
  var viewport=document.getElementById('viewport');
  if(svg&&viewport&&svg.viewBox&&svg.viewBox.baseVal){
    var wrap=svg.parentNode;
    var vb=svg.viewBox.baseVal;
    var baseW=vb.width||1, baseH=vb.height||1;
    var state={x:0,y:0,k:1};
    var apply=function(){viewport.setAttribute('transform','translate('+state.x+' '+state.y+') scale('+state.k+')')};
    var clamp=function(v,a,b){return Math.max(a,Math.min(b,v))};
    var zoomAt=function(factor,px,py){
      var k2=clamp(state.k*factor,0.25,3);
      var f=k2/state.k;
      state.x=px-(px-state.x)*f;
      state.y=py-(py-state.y)*f;
      state.k=k2;
      apply();
    };
    var point=function(evt){
      var pt=svg.createSVGPoint();
      pt.x=evt.clientX; pt.y=evt.clientY;
      var m=svg.getScreenCTM();
      if(!m)return {x:0,y:0};
      return pt.matrixTransform(m.inverse());
    };
    fit=function(){state.x=0;state.y=0;state.k=1;apply()};
    var fitHeight=function(){
      var rect=wrap.getBoundingClientRect();
      if(!rect.width)return;
      var ideal=rect.width*baseH/baseW+20;
      wrap.style.height=Math.max(420,Math.min(860,ideal))+'px';
    };
    fitHeight();
    window.addEventListener('resize',fitHeight);

    svg.addEventListener('wheel',function(e){
      e.preventDefault();
      var p=point(e);
      zoomAt(e.deltaY<0?1.12:1/1.12,p.x,p.y);
    },{passive:false});

    var drag=null;
    svg.addEventListener('pointerdown',function(e){
      if(e.button!==0)return;
      drag={x:e.clientX,y:e.clientY,sx:state.x,sy:state.y};
      wrap.classList.add('grabbing');
      try{svg.setPointerCapture(e.pointerId)}catch(_){}
    });
    svg.addEventListener('pointermove',function(e){
      if(!drag)return;
      var rect=svg.getBoundingClientRect();
      if(!rect.width||!rect.height)return;
      var ux=baseW/rect.width, uy=baseH/rect.height;
      state.x=drag.sx+(e.clientX-drag.x)*ux;
      state.y=drag.sy+(e.clientY-drag.y)*uy;
      apply();
    });
    var endDrag=function(e){
      if(!drag)return;
      drag=null;
      wrap.classList.remove('grabbing');
      try{svg.releasePointerCapture(e.pointerId)}catch(_){}
    };
    svg.addEventListener('pointerup',endDrag);
    svg.addEventListener('pointercancel',endDrag);

    var zin=document.getElementById('zoom-in');
    var zout=document.getElementById('zoom-out');
    var zreset=document.getElementById('zoom-reset');
    if(zin)zin.addEventListener('click',function(){zoomAt(1.2,baseW/2,baseH/2)});
    if(zout)zout.addEventListener('click',function(){zoomAt(1/1.2,baseW/2,baseH/2)});
    if(zreset)zreset.addEventListener('click',fit);

    var canvasSearch=document.getElementById('canvas-search');
    var nodes=[].slice.call(document.querySelectorAll('.tbl'));
    var edges=[].slice.call(document.querySelectorAll('.edge'));
    if(canvasSearch){
      canvasSearch.addEventListener('input',function(){
        var q=canvasSearch.value.trim().toLowerCase();
        var hit={};
        nodes.forEach(function(el){
          var text=(el.getAttribute('data-search')||'').toLowerCase();
          var ok=!q||text.indexOf(q)>=0;
          el.classList.toggle('is-dim',!ok);
          el.classList.toggle('is-hit',!!q&&ok);
          if(ok)hit[el.getAttribute('data-table')]=1;
        });
        edges.forEach(function(el){
          var ok=!q||(hit[el.getAttribute('data-from')]&&hit[el.getAttribute('data-to')]);
          el.classList.toggle('is-dim',!ok);
        });
      });
    }
  }

  var tabs=[].slice.call(document.querySelectorAll('.tab'));
  var panels={diagram:document.getElementById('panel-diagram'),dictionary:document.getElementById('panel-dictionary')};
  tabs.forEach(function(t){
    t.addEventListener('click',function(){
      var name=t.getAttribute('data-tab');
      tabs.forEach(function(x){
        var on=x===t;
        x.classList.toggle('active',on);
        x.setAttribute('aria-selected',on?'true':'false');
      });
      Object.keys(panels).forEach(function(k){
        if(panels[k])panels[k].classList.toggle('hidden',k!==name);
      });
      if(name==='diagram')fit();
    });
  });

  var dictSearch=document.getElementById('dict-search');
  var cards=[].slice.call(document.querySelectorAll('.dict-card'));
  var count=document.getElementById('dict-count');
  if(dictSearch){
    var update=function(){
      var q=dictSearch.value.trim().toLowerCase();
      var hits=0;
      cards.forEach(function(el){
        var text=(el.getAttribute('data-search')||el.textContent||'').toLowerCase();
        var ok=!q||text.indexOf(q)>=0;
        el.classList.toggle('hidden',!ok);
        if(ok)hits++;
      });
      if(count)count.textContent=q?('匹配 '+hits+' 张表'):(hits+' 张表');
    };
    dictSearch.addEventListener('input',update);
    if(count)count.textContent=cards.length+' 张表';
  }
})();
`
